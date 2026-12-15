package launcherui

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/bootstrap"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/provision"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/sysnet"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type DialogHooks struct {
	PickDir  func(title string) string
	PickFile func(title string, exts []string) string
	Confirm  func(title, message, detail string) bool
}

func initialStepStates() []app.SetupStepState {
	return []app.SetupStepState{
		{Index: 0, Title: "Cài đặt PostgreSQL 18 & Open POS Server", Status: "pending"},
		{Index: 1, Title: "Khởi tạo cơ sở dữ liệu PostgreSQL 18", Status: "pending"},
		{Index: 2, Title: "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", Status: "pending"},
		{Index: 3, Title: "Cấu hình Windows Firewall cho mạng LAN", Status: "pending"},
		{Index: 4, Title: "Khởi động Open POS Server & tạo Quản lý đầu tiên", Status: "pending"},
	}
}

func stepStatusLabel(status string) string {
	switch status {
	case "running":
		return "Đang chạy"
	case "done":
		return "Hoàn tất"
	case "warning":
		return "Cảnh báo"
	case "error":
		return "Lỗi"
	default:
		return "Chờ"
	}
}

func WizardView(coord *app.Coordinator, dialogs DialogHooks) {
	c := ui.Current()
	step := ui.NewSignal(1)

	// Step 1 state
	initialDir := workspace.DefaultWindowsDir
	if root := strings.TrimSpace(coord.Layout().Root); root != "" {
		initialDir = root
	}
	dataDir := ui.NewSignal(initialDir)
	dirValidation := ui.NewMemoFunc(func() workspace.ValidationResult {
		return workspace.ValidateTarget(dataDir.Get())
	}, func(a, b workspace.ValidationResult) bool {
		return a.Valid == b.Valid && a.FreeBytes == b.FreeBytes && a.Error == b.Error && slices.Equal(a.Warnings, b.Warnings)
	})
	dirInspection := ui.NewMemo(func() workspace.Inspection {
		return workspace.Inspect(dataDir.Get())
	})

	// Step 2 state
	pgOverride := ui.NewSignal("")
	srvOverride := ui.NewSignal("")
	detection := ui.NewMemo(func() provision.Detection {
		return coord.DetectComponents(dataDir.Get())
	})

	// Step 3 state
	displayName := ui.NewSignal("Quản lý cửa hàng")
	loginCode := ui.NewSignal("MGR01")
	pin := ui.NewSignal("")
	confirmPin := ui.NewSignal("")
	showPin := ui.NewSignal(false)

	serverPortStr := ui.NewSignal("8080")
	pgPortStr := ui.NewSignal("5432")
	lanEnabled := ui.NewSignal(true)
	openFirewall := ui.NewSignal(true)

	adapters, _ := sysnet.DiscoverLANIPs()
	ipList := make([]string, 0, len(adapters))
	defaultIP := ""
	for _, a := range adapters {
		ipList = append(ipList, a.IP)
		if defaultIP == "" && a.Preferred {
			defaultIP = a.IP
		}
	}
	if defaultIP == "" && len(ipList) > 0 {
		defaultIP = ipList[0]
	}
	lanIP := ui.NewSignal(defaultIP)
	ipListSig := ui.NewSignalFunc(ipList, slices.Equal)

	advancedOpen := ui.NewSignal(false)
	initPW, _ := config.GenerateDBPassword()
	dbPassword := ui.NewSignal(initPW)
	showDBPass := ui.NewSignal(false)

	errName := ui.NewSignal("")
	errCode := ui.NewSignal("")
	errPin := ui.NewSignal("")
	errConfirmPin := ui.NewSignal("")
	errPorts := ui.NewSignal("")

	seedNetworkFromExisting := func(dir string) {
		cfg, err := config.Load(workspace.NewLayout(strings.TrimSpace(dir)).ConfigFile)
		if err != nil {
			return
		}
		serverPortStr.Set(strconv.Itoa(cfg.Server.Port))
		pgPortStr.Set(strconv.Itoa(cfg.Postgres.Port))
		lanEnabled.Set(cfg.Server.LANEnabled)
		if ip := strings.TrimSpace(cfg.Server.LANIP); ip != "" {
			lanIP.Set(ip)
			opts := slices.Clone(ipListSig.Peek())
			if !slices.Contains(opts, ip) {
				opts = append([]string{ip}, opts...)
				ipListSig.Set(opts)
			}
		}
	}

	// Step 4 state
	stepStates := ui.NewSignalFunc(initialStepStates(), nil)
	runningSetup := ui.NewSignal(false)
	setupErr := ui.NewSignal("")

	// Guard background work so stale callbacks never write after unmount or after
	// a newer attempt has superseded them.
	var alive atomic.Bool
	alive.Store(true)
	var setupGen atomic.Int64
	var openGen atomic.Int64
	var setupMu sync.Mutex
	var cancelSetup context.CancelFunc
	ui.OnCleanup(func() {
		alive.Store(false)
		setupMu.Lock()
		if cancelSetup != nil {
			cancelSetup()
		}
		setupMu.Unlock()
	})

	runPipeline := func() {
		srvPort, _ := strconv.Atoi(strings.TrimSpace(serverPortStr.Peek()))
		pgPort, _ := strconv.Atoi(strings.TrimSpace(pgPortStr.Peek()))
		in := app.WizardInput{
			DataDir:             strings.TrimSpace(dataDir.Peek()),
			PGLocalOverride:     pgOverride.Peek(),
			ServerLocalOverride: srvOverride.Peek(),
			PGPort:              pgPort,
			ServerPort:          srvPort,
			DBPassword:          dbPassword.Peek(),
			LANEnabled:          lanEnabled.Peek(),
			LANIP:               lanIP.Peek(),
			OpenFirewall:        openFirewall.Peek(),
			Manager: bootstrap.ManagerInput{
				DisplayName: displayName.Peek(),
				LoginCode:   loginCode.Peek(),
				Pin:         pin.Peek(),
				ConfirmPin:  confirmPin.Peek(),
			},
		}
		runningSetup.Set(true)
		setupErr.Set("")
		stepStates.Set(initialStepStates())
		gen := setupGen.Add(1)
		setupMu.Lock()
		if cancelSetup != nil {
			cancelSetup()
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancelSetup = cancel
		setupMu.Unlock()
		go func() {
			defer cancel()
			err := coord.RunWizardSetup(ctx, in, func(st app.SetupStepState) {
				if !alive.Load() || setupGen.Load() != gen {
					return
				}
				c.Post(func() {
					if !alive.Load() || setupGen.Load() != gen {
						return
					}
					cur := slices.Clone(stepStates.Peek())
					if st.Index >= 0 && st.Index < len(cur) {
						cur[st.Index] = st
						stepStates.Set(cur)
					}
				})
			})
			if !alive.Load() || setupGen.Load() != gen {
				return
			}
			c.Post(func() {
				if !alive.Load() || setupGen.Load() != gen {
					return
				}
				runningSetup.Set(false)
				if err != nil {
					setupErr.Set(config.RedactSecrets(err.Error()))
				} else {
					c.Toast("Thiết lập Open POS hoàn tất!")
				}
			})
		}()
	}

	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(20, 20), s.Gap(14)).Children(func() {
			ui.Column().Style(s.Width(680), s.Gap(12)).Children(func() {
				// Header
				ui.Column().Style(s.Gap(4)).Children(func() {
					ui.Text("Thiết lập Open POS Launcher").Style(pageTitleStyle)
					ui.Text("Cài đặt cơ sở dữ liệu PostgreSQL 18 và máy chủ POS trong vài bước.").Style(mutedTextStyle)
				})

				// 4-step indicator
				ui.Row().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
					for i, label := range []string{"1. Thư mục", "2. Thành phần", "3. Cấu hình", "4. Khởi tạo"} {
						idx := i + 1
						ui.Box().Style(s.Dynamic(func() s.Attr {
							bg := s.Palette.SurfaceHover
							fg := s.Palette.TextMuted
							if step.Get() == idx {
								bg = s.Palette.Accent
								fg = s.Palette.AccentText
							} else if step.Get() > idx {
								bg = s.Palette.Selection
								fg = s.Palette.Text
							}
							return s.Of(s.Grow(1), s.Padding(6, 10), s.Radius(8), s.Background(bg), s.TextColor(fg), s.Align(s.Center))
						})).Label(func() string {
							switch {
							case step.Get() == idx:
								return label + " (đang xem)"
							case step.Get() > idx:
								return label + " (đã xong)"
							default:
								return label
							}
						}).Children(func() {
							ui.Text(label).Style(s.FontSize(12), s.Dynamic(func() s.Attr {
								if step.Get() == idx {
									return s.FontWeight(s.Bold)
								}
								return s.FontWeight(s.Semibold)
							}))
						})
					}
				})

				// Step 1
				ui.Show(func() bool { return step.Get() == 1 }, func() {
					Card(func() {
						ui.Text("Chọn thư mục lưu dữ liệu quán").Style(sectionHeadStyle)
						ui.Text("Mọi dữ liệu bán hàng, ảnh thực đơn, log và runtime đều nằm gọn trong thư mục này.").Style(mutedTextStyle)
						ui.Row().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
							ui.TextInput(dataDir).Label("Thư mục dữ liệu").Style(s.Grow(1))
							ui.Button("Chọn thư mục...").OnClick(func() {
								if dialogs.PickDir != nil {
									if picked := dialogs.PickDir("Chọn thư mục dữ liệu Open POS"); picked != "" {
										dataDir.Set(picked)
									}
								}
							})
						})
						FieldError(func() string { return dirValidation.Get().Error })
						ui.Show(func() bool { return len(dirValidation.Get().Warnings) > 0 }, func() {
							ui.Text(func() string {
								return strings.Join(dirValidation.Get().Warnings, " ")
							}).Style(s.FontSize(12), s.TextColor(warningTextColor))
						})
						ui.Show(func() bool { return dirInspection.Get().HasExistingInstallation }, func() {
							ui.Row().Style(s.Padding(12), s.Radius(8), s.Background(s.Palette.Selection), s.Align(s.Center), s.Gap(12), s.Width(s.Fill)).Children(func() {
								ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
									ui.Text("Phát hiện dữ liệu Open POS có sẵn").Style(s.FontWeight(s.Semibold))
									ui.Text("Bạn có thể kết nối lại dữ liệu cũ mà không khởi tạo lại cơ sở dữ liệu.").Style(mutedTextStyle)
								})
								ui.Button("Mở lại dữ liệu có sẵn").OnClick(func() {
									dir := dataDir.Peek()
									insp := workspace.Inspect(dir)
									if !insp.HasPostgresBin || !insp.HasServerExe {
										seedNetworkFromExisting(dir)
										step.Set(2)
										return
									}
									gen := openGen.Add(1)
									go func() {
										err := coord.OpenExistingWorkspace(context.Background(), dir)
										if !alive.Load() || openGen.Load() != gen {
											return
										}
										c.Post(func() {
											if !alive.Load() || openGen.Load() != gen {
												return
											}
											if err != nil {
												c.AddToast(ui.Toast{
													Title:       "Không mở được dữ liệu cũ",
													Description: config.RedactSecrets(err.Error()),
													Type:        "error",
												})
											}
										})
									}()
								})
							})
						})
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
							ui.PrimaryButton("Tiếp tục").Disabled(func() bool { return !dirValidation.Get().Valid }).OnClick(func() {
								seedNetworkFromExisting(dataDir.Peek())
								step.Set(2)
							})
						})
					})
				})

				// Step 2
				ui.Show(func() bool { return step.Get() == 2 }, func() {
					Card(func() {
						ui.Text("Thành phần cài đặt (Hybrid)").Style(sectionHeadStyle)
						ui.Text("Ưu tiên dùng file có sẵn; nếu chưa có Launcher sẽ tự tải và kiểm tra SHA256.").Style(mutedTextStyle)

						// Postgres card
						ui.Row().Style(s.Padding(12), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Align(s.Center), s.Gap(12), s.Width(s.Fill)).Children(func() {
							ui.Icon(IconDatabase)
							ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
								ui.Text("PostgreSQL 18").Style(s.FontWeight(s.Semibold))
								ui.Text(func() string {
									if p := pgOverride.Get(); p != "" {
										return "Tệp local: " + p
									}
									return detection.Get().Postgres.Detail
								}).Style(mutedTextStyle)
							})
							ui.Button("Chọn file local...").OnClick(func() {
								if dialogs.PickFile != nil {
									if p := dialogs.PickFile("Chọn gói PostgreSQL 18 (.zip)", []string{"zip"}); p != "" {
										pgOverride.Set(p)
									}
								}
							})
						})

						// Open POS Server card
						ui.Row().Style(s.Padding(12), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Align(s.Center), s.Gap(12), s.Width(s.Fill)).Children(func() {
							ui.Icon(IconServer)
							ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
								ui.Text("Open POS Server").Style(s.FontWeight(s.Semibold))
								ui.Text(func() string {
									if p := srvOverride.Get(); p != "" {
										return "Tệp local: " + p
									}
									return detection.Get().Server.Detail
								}).Style(mutedTextStyle)
							})
							ui.Button("Chọn file local...").OnClick(func() {
								if dialogs.PickFile != nil {
									if p := dialogs.PickFile("Chọn open-pos.exe hoặc gói .zip", []string{"exe", "zip"}); p != "" {
										srvOverride.Set(p)
									}
								}
							})
						})

						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
							ui.Button("Quay lại").OnClick(func() { step.Set(1) })
							ui.PrimaryButton("Tiếp tục").OnClick(func() { step.Set(3) })
						})
					})
				})

				// Step 3
				ui.Show(func() bool { return step.Get() == 3 }, func() {
					Card(func() {
						ui.Text("Tài khoản Quản lý đầu tiên").Style(sectionHeadStyle)
						ui.Row().Style(s.Gap(12), s.Width(s.Fill)).Children(func() {
							ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
								ui.Text("Tên hiển thị *").Style(labelStyle)
								ui.TextInput(displayName).Label("Tên hiển thị").Style(s.Width(s.Fill))
								FieldError(errName.Get)
							})
							ui.Column().Style(s.Width(200), s.Gap(4)).Children(func() {
								ui.Text("Mã đăng nhập *").Style(labelStyle)
								ui.TextInput(loginCode).Label("Mã đăng nhập").Style(s.Width(s.Fill))
								FieldError(errCode.Get)
							})
						})
						ui.Row().Style(s.Gap(12), s.Width(s.Fill)).Children(func() {
							ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
								ui.Text("Mã PIN (4–8 chữ số) *").Style(labelStyle)
								ui.TextInput(pin).Password(func() bool { return !showPin.Get() }).Label("Mã PIN").Style(s.Width(s.Fill))
								FieldError(errPin.Get)
							})
							ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
								ui.Text("Xác nhận mã PIN *").Style(labelStyle)
								ui.TextInput(confirmPin).Password(func() bool { return !showPin.Get() }).Label("Xác nhận mã PIN").Style(s.Width(s.Fill))
								FieldError(errConfirmPin.Get)
							})
						})
						ui.Checkbox(showPin, "Hiện mã PIN")

						ui.Text("Cổng & Mạng LAN").Style(sectionHeadStyle)
						ui.Row().Style(s.Gap(12), s.Width(s.Fill), s.Align(s.Center)).Children(func() {
							ui.Column().Style(s.Width(160), s.Gap(4)).Children(func() {
								ui.Text("Cổng Open POS").Style(labelStyle)
								ui.TextInput(serverPortStr).Label("Cổng Open POS").Style(s.Width(s.Fill))
							})
							ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
								ui.Text("Địa chỉ IP mạng LAN").Style(labelStyle)
								ui.Show(func() bool { return len(ipListSig.Get()) > 0 }, func() {
									ui.Select(lanIP, ipListSig).Label("Địa chỉ IP mạng LAN").Style(s.Width(s.Fill)).Disabled(func() bool {
										return !lanEnabled.Get()
									})
								}, func() {
									ui.Text("Không phát hiện địa chỉ mạng LAN; máy vẫn dùng được ở chế độ cục bộ.").Style(mutedTextStyle)
								})
							})
						})
						ui.Checkbox(lanEnabled, "Cho phép thiết bị nhân viên truy cập qua mạng LAN")
						ui.Checkbox(openFirewall, "Tự động mở Windows Firewall cho mạng nội bộ (hỏi UAC 1 lần)")
						FieldError(errPorts.Get)

						ui.Collapsible("Nâng cao (Cổng & mật khẩu PostgreSQL)", advancedOpen, func() {
							ui.Column().Style(s.Gap(10), s.Padding(8, 0)).Children(func() {
								ui.Column().Style(s.Width(180), s.Gap(4)).Children(func() {
									ui.Text("Cổng PostgreSQL (chỉ localhost)").Style(labelStyle)
									ui.TextInput(pgPortStr).Label("Cổng PostgreSQL").Style(s.Width(s.Fill))
								})
								ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
									ui.Text("Mật khẩu DB PostgreSQL (tự sinh mạnh)").Style(labelStyle)
									ui.Row().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
										ui.TextInput(dbPassword).Password(func() bool { return !showDBPass.Get() }).Label("Mật khẩu DB").Style(s.Grow(1))
										ui.Button("Tạo lại").OnClick(func() {
											if pw, err := config.GenerateDBPassword(); err == nil {
												dbPassword.Set(pw)
											}
										})
									})
									ui.Checkbox(showDBPass, "Hiện mật khẩu DB")
								})
							})
						})

						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
							ui.Button("Quay lại").OnClick(func() { step.Set(2) })
							ui.PrimaryButton("Bắt đầu cài đặt").OnClick(func() {
								fe := bootstrap.ValidateManagerInput(bootstrap.ManagerInput{
									DisplayName: displayName.Peek(),
									LoginCode:   loginCode.Peek(),
									Pin:         pin.Peek(),
									ConfirmPin:  confirmPin.Peek(),
								})
								errName.Set(fe["display_name"])
								errCode.Set(fe["login_code"])
								errPin.Set(fe["pin"])
								errConfirmPin.Set(fe["confirm_pin"])

								srvPort, serr := strconv.Atoi(strings.TrimSpace(serverPortStr.Peek()))
								pgPort, perr := strconv.Atoi(strings.TrimSpace(pgPortStr.Peek()))
								pErr := ""
								switch {
								case serr != nil || srvPort < 1 || srvPort > 65535:
									pErr = "Cổng Open POS không hợp lệ (1–65535)."
								case perr != nil || pgPort < 1 || pgPort > 65535:
									pErr = "Cổng PostgreSQL không hợp lệ (1–65535)."
								case srvPort == pgPort:
									pErr = "Cổng Open POS và PostgreSQL không được trùng nhau."
								case !sysnet.IsTCPPortAvailable("127.0.0.1", srvPort):
									pErr = fmt.Sprintf("Cổng %d đang được ứng dụng khác sử dụng.", srvPort)
								case !sysnet.IsTCPPortAvailable("127.0.0.1", pgPort):
									pErr = fmt.Sprintf("Cổng PostgreSQL %d đang được sử dụng.", pgPort)
								}
								errPorts.Set(pErr)
								if len(fe) > 0 || pErr != "" {
									return
								}
								step.Set(4)
								runPipeline()
							})
						})
					})
				})

				// Step 4
				ui.Show(func() bool { return step.Get() == 4 }, func() {
					Card(func() {
						ui.Text("Đang khởi tạo hệ thống").Style(sectionHeadStyle)
						ui.For(stepStates, func(st app.SetupStepState) int { return st.Index }, func(st app.SetupStepState) {
							ui.Column().Style(s.Gap(4), s.Padding(4, 0), s.Width(s.Fill)).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween), s.Width(s.Fill)).Children(func() {
									ui.Text(st.Title).Style(s.FontWeight(s.Medium))
									ui.Text(stepStatusLabel(st.Status)).Style(s.Dynamic(func() s.Attr {
										col := s.Palette.TextMuted
										switch st.Status {
										case "done":
											col = s.Palette.Success
										case "warning":
											col = warningTextColor
										case "error":
											col = s.Palette.Danger
										case "running":
											col = s.Palette.Accent
										}
										return s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(col))
									}))
								})
								if st.Detail != "" {
									ui.Text(config.RedactSecrets(st.Detail)).Style(mutedTextStyle)
								}
								if st.Status == "running" {
									ui.ProgressBar(st.Progress).Label(st.Title)
								}
							})
						})
						FieldError(setupErr.Get)
						ui.Show(func() bool { return setupErr.Get() != "" && !runningSetup.Get() }, func() {
							ui.Row().Style(s.Gap(8), s.Justify(s.End), s.Width(s.Fill)).Children(func() {
								ui.Button("Quay lại cấu hình").OnClick(func() { step.Set(3) })
								ui.PrimaryButton("Thử lại").OnClick(runPipeline)
							})
						})
					})
				})
			})
		})
	})
}
