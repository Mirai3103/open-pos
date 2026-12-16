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
	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/provision"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/sysnet"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type DialogHooks struct {
	PickDir       func(title string) string
	PickFile      func(title string, exts []string) string
	Confirm       func(title, message, detail string) bool
	ConfirmAction func(title, message, detail, actionLabel string) bool
}

type wizardStepMeta struct {
	Index    int
	Title    string
	Subtitle string
}

var (
	wizardSteps = []wizardStepMeta{
		{Index: 1, Title: "THƯ MỤC", Subtitle: "Nơi lưu dữ liệu quán"},
		{Index: 2, Title: "THÀNH PHẦN", Subtitle: "PostgreSQL & POS"},
		{Index: 3, Title: "CẤU HÌNH", Subtitle: "Cổng mạng & cửa hàng"},
		{Index: 4, Title: "KHỞI TẠO", Subtitle: "Cài đặt dịch vụ"},
	}

	wizardHardShadow = s.BoxShadow{X: 3, Y: 3, Blur: 0, Color: wizardShadowColor}
	wizardBtnShadow  = s.Shadow(s.BoxShadow{X: 2, Y: 2, Blur: 0, Color: wizardShadowColor})
)

func initialStepStates() []app.SetupStepState {
	appName := brand.Current().AppName
	return []app.SetupStepState{
		{Index: 0, Title: fmt.Sprintf("Cài đặt PostgreSQL 18 & %s Server", appName), Status: "pending"},
		{Index: 1, Title: "Khởi tạo cơ sở dữ liệu PostgreSQL 18", Status: "pending"},
		{Index: 2, Title: "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", Status: "pending"},
		{Index: 3, Title: "Cấu hình Windows Firewall cho mạng LAN", Status: "pending"},
		{Index: 4, Title: fmt.Sprintf("Khởi động %s Server & tạo Quản lý đầu tiên", appName), Status: "pending"},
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

func dashedDivider() {
	ui.Box().Style(s.Width(s.Fill), s.Height(1)).Draw(func(p *ui.Painter, r ui.Rect) {
		const dash, gap = float32(4), float32(4)
		for x := r.X; x < r.X+r.W; x += dash + gap {
			w := min(dash, r.X+r.W-x)
			p.Fill(ui.Rect{X: x, Y: r.Y, W: w, H: 1}, s.Palette.Border, 0)
		}
	})
}

func formatFreeGB(freeBytes uint64) string {
	if freeBytes == 0 {
		return ""
	}
	gb := float64(freeBytes) / (1024 * 1024 * 1024)
	if gb >= 10 {
		return fmt.Sprintf("Dung lượng trống: %.0f GB", gb)
	}
	return fmt.Sprintf("Dung lượng trống: %.1f GB", gb)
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
					c.Toast(fmt.Sprintf("Thiết lập %s hoàn tất!", brand.Current().AppName))
				}
			})
		}()
	}

	validateAndStartStep3 := func() {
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
			pErr = fmt.Sprintf("Cổng %s không hợp lệ (1–65535).", brand.Current().AppName)
		case perr != nil || pgPort < 1 || pgPort > 65535:
			pErr = "Cổng PostgreSQL không hợp lệ (1–65535)."
		case srvPort == pgPort:
			pErr = fmt.Sprintf("Cổng %s và PostgreSQL không được trùng nhau.", brand.Current().AppName)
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
	}

	openExisting := func() {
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
	}

	// Split-panel root: 288px left progress rail + flex-1 content pane
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		wizardSidebar(step, runningSetup)

		ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
			// Scrollable main body
			ui.ScrollView().Style(s.Grow(1), s.Shrink(1), s.Height(0), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(28, 32), s.Gap(16)).Children(func() {
					// Step badge
					ui.Row().Style(s.Width(s.Fill)).Children(func() {
						ui.Box().Style(
							s.Padding(4, 10),
							s.Radius(6),
							s.BorderWidth(1),
							s.BorderColor(s.Palette.BorderStrong),
							s.Background(s.Palette.Surface),
						).Children(func() {
							ui.Text(func() string {
								return fmt.Sprintf("BƯỚC %d / 4", step.Get())
							}).Style(monoTextStyle, s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
						})
					})

					ui.Show(func() bool { return step.Get() == 1 }, func() {
						wizardStep1(dataDir, dirValidation, dirInspection, dialogs, openExisting)
					})
					ui.Show(func() bool { return step.Get() == 2 }, func() {
						wizardStep2(pgOverride, srvOverride, detection, dialogs)
					})
					ui.Show(func() bool { return step.Get() == 3 }, func() {
						wizardStep3(
							displayName, loginCode, pin, confirmPin, showPin,
							serverPortStr, pgPortStr, lanEnabled, openFirewall,
							lanIP, ipListSig, advancedOpen, dbPassword, showDBPass,
							errName, errCode, errPin, errConfirmPin, errPorts,
						)
					})
					ui.Show(func() bool { return step.Get() == 4 }, func() {
						wizardStep4(stepStates)
					})

					// Inline setup error on step 4
					ui.Show(func() bool { return step.Get() == 4 }, func() {
						FieldError(setupErr.Get)
					})
				})
			})

			// Pinned bottom action bar
			wizardFooter(step, dataDir, dirValidation, runningSetup, setupErr, seedNetworkFromExisting, validateAndStartStep3, runPipeline)
		})
	})
}

func wizardSidebar(step *ui.Signal[int], runningSetup *ui.Signal[bool]) {
	ui.Column().Style(
		s.Width(288),
		s.Height(s.Fill),
		s.Background(s.Palette.Surface),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(s.Palette.Border),
		s.Padding(20),
		s.Gap(16),
	).Children(func() {
		// Brand header
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Box().Style(
				s.Width(42),
				s.Height(42),
				s.Radius(8),
				s.Background(s.Palette.Background),
				s.BorderWidth(1.5),
				s.BorderColor(s.Palette.BorderStrong),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Shrink(0),
			).Children(func() {
				ui.Icon(IconCoffee).Style(s.Width(22), s.Height(22), s.TextColor(s.Palette.Accent))
			})
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				b := brand.Current()
				ui.Text(strings.ToUpper(b.AppName)).Style(s.FontSize(16), s.FontWeight(s.Bold))
				ui.Text("Thiết lập "+b.LauncherName).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		})

		dashedDivider()

		ui.Text("TIẾN TRÌNH [4 BƯỚC]").Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))

		// Vertical step list
		ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			for _, meta := range wizardSteps {
				m := meta
				ui.Row().Style(s.Dynamic(func() s.Attr {
					cur := step.Get()
					base := s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Radius(8), s.Gap(12), s.Align(s.Center))
					switch {
					case cur == m.Index:
						return s.Of(
							base,
							s.Background(s.Palette.Background),
							s.BorderWidth(1.5),
							s.BorderStyle(s.Solid),
							s.BorderColor(s.Palette.Accent),
							s.Shadow(wizardHardShadow),
						)
					case cur > m.Index:
						cursor := s.CursorPointer
						if runningSetup.Get() {
							cursor = s.CursorDefault
						}
						return s.Of(
							base,
							s.Background(s.Palette.Selection),
							s.BorderWidth(1),
							s.BorderStyle(s.Solid),
							s.BorderColor(s.Palette.BorderStrong),
							s.Shadow(s.BoxShadow{}),
							s.Cursor(cursor),
						)
					default:
						return s.Of(
							base,
							s.Background(s.Palette.Surface),
							s.BorderWidth(1),
							s.BorderStyle(s.Dashed),
							s.BorderColor(s.Palette.Border),
							s.Shadow(s.BoxShadow{}),
						)
					}
				})).Label(func() string {
					switch {
					case step.Get() == m.Index:
						return fmt.Sprintf("%d. %s (đang xem)", m.Index, m.Title)
					case step.Get() > m.Index:
						return fmt.Sprintf("%d. %s (đã xong)", m.Index, m.Title)
					default:
						return fmt.Sprintf("%d. %s", m.Index, m.Title)
					}
				}).OnClick(func() {
					if !runningSetup.Peek() && m.Index < step.Peek() {
						step.Set(m.Index)
					}
				}).Children(func() {
					// Step number / check square badge
					ui.Box().Style(s.Dynamic(func() s.Attr {
						cur := step.Get()
						base := s.Of(s.Width(28), s.Height(28), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.Shrink(0))
						switch {
						case cur == m.Index:
							return s.Of(base, s.Background(s.Palette.Accent))
						case cur > m.Index:
							return s.Of(base, s.Background(s.Palette.Success))
						default:
							return s.Of(base, s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
						}
					})).Children(func() {
						ui.Show(func() bool { return step.Get() > m.Index }, func() {
							ui.Icon(IconCheck).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.AccentText))
						}, func() {
							ui.Text(strconv.Itoa(m.Index)).Style(monoTextStyle, s.FontSize(12), s.FontWeight(s.Bold), s.Dynamic(func() s.Attr {
								if step.Get() == m.Index {
									return s.TextColor(s.Palette.AccentText)
								}
								return s.TextColor(s.Palette.TextMuted)
							}))
						})
					})

					ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						ui.Text(m.Title).Style(s.FontSize(13), s.Dynamic(func() s.Attr {
							cur := step.Get()
							if cur == m.Index {
								return s.Of(s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
							}
							if cur > m.Index {
								return s.Of(s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
							}
							return s.Of(s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
						}))
						ui.Text(m.Subtitle).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					})
				})
			}
		})

		ui.Box().Style(s.Grow(1))

		dashedDivider()

		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text("[GÓI CÀI ĐẶT]").Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
			ui.Text("• PostgreSQL 18 Engine").Style(monoTextStyle, s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.Text(fmt.Sprintf("• %s Local Server", brand.Current().AppName)).Style(monoTextStyle, s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
	})
}

func wizardStep1(
	dataDir *ui.Signal[string],
	dirValidation *ui.Memo[workspace.ValidationResult],
	dirInspection *ui.Memo[workspace.Inspection],
	dialogs DialogHooks,
	openExisting func(),
) {
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Text("Chọn thư mục lưu dữ liệu quán").Style(pageTitleStyle)
		ui.Text("Mọi dữ liệu bán hàng, ảnh thực đơn, log và runtime đều nằm gọn trong thư mục này.").Style(mutedTextStyle)
	})

	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Text("ĐƯỜNG DẪN THƯ MỤC").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Gap(10), s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.TextInput(dataDir).Label("Thư mục dữ liệu").Style(s.Grow(1), monoTextStyle)
			ui.Button("Chọn thư mục...").Style(wizardBtnShadow).OnClick(func() {
				if dialogs.PickDir != nil {
					if picked := dialogs.PickDir("Chọn thư mục dữ liệu " + brand.Current().AppName); picked != "" {
						dataDir.Set(picked)
					}
				}
			})
		})
		FieldError(func() string { return dirValidation.Get().Error })
	})

	ui.Show(func() bool { return len(dirValidation.Get().Warnings) > 0 }, func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(14, 16),
			s.Gap(6),
			s.Radius(8),
			s.Background(s.Palette.Surface),
			ui.GradientFill(ui.Stripes{
				Color: wizardStripeColor,
				Width: 6,
				Gap:   10,
				Angle: 45,
			}),
			s.BorderWidth(1.5),
			s.BorderStyle(s.Dashed),
			s.BorderColor(s.Palette.Warning),
		).Children(func() {
			ui.Text("[!] CẢNH BÁO ĐƯỜNG DẪN").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(warningTextColor))
			ui.Text(func() string {
				return strings.Join(dirValidation.Get().Warnings, " ")
			}).Style(s.FontSize(13), s.TextColor(warningTextColor))
			ui.Show(func() bool {
				return !strings.EqualFold(strings.TrimSpace(dataDir.Get()), workspace.DefaultWindowsDir)
			}, func() {
				ui.Row().Style(s.Padding(2, 0, 0, 0)).Children(func() {
					ui.Box().Style(
						s.Padding(4, 8),
						s.Radius(4),
						s.Background(s.Palette.Background),
						s.BorderWidth(1),
						s.BorderColor(s.Palette.BorderStrong),
						s.Cursor(s.CursorPointer),
					).Label("Dùng đường dẫn đề xuất").OnClick(func() {
						dataDir.Set(workspace.DefaultWindowsDir)
					}).Children(func() {
						ui.Text("> Dùng đường dẫn đề xuất: "+workspace.DefaultWindowsDir).Style(monoTextStyle, s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent))
					})
				})
			})
		})
	})

	ui.Show(func() bool { return dirInspection.Get().HasExistingInstallation }, func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(14, 16),
			s.Radius(8),
			s.Background(s.Palette.Selection),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.BorderStrong),
			s.Align(s.Center),
			s.Gap(12),
		).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text(fmt.Sprintf("Phát hiện dữ liệu %s có sẵn", brand.Current().AppName)).Style(s.FontWeight(s.Semibold))
				ui.Text("Bạn có thể kết nối lại dữ liệu cũ mà không khởi tạo lại cơ sở dữ liệu.").Style(mutedTextStyle)
			})
			ui.Button("Mở lại dữ liệu có sẵn").Style(wizardBtnShadow).OnClick(openExisting)
		})
	})
}

func wizardStep2(
	pgOverride *ui.Signal[string],
	srvOverride *ui.Signal[string],
	detection *ui.Memo[provision.Detection],
	dialogs DialogHooks,
) {
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Text("Thành phần cài đặt (Hybrid)").Style(pageTitleStyle)
		ui.Text("Ưu tiên dùng file có sẵn; nếu chưa có Launcher sẽ tự tải và kiểm tra SHA256.").Style(mutedTextStyle)
	})

	componentCard := func(icon *ui.SVG, title string, override *ui.Signal[string], detail func() string, pickTitle string, exts []string) {
		ui.Row().Style(
			s.Padding(14, 16),
			s.Radius(8),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.Align(s.Center),
			s.Gap(12),
			s.Width(s.Fill),
		).Children(func() {
			ui.Box().Style(
				s.Width(38),
				s.Height(38),
				s.Radius(6),
				s.Background(s.Palette.Background),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.BorderStrong),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Shrink(0),
			).Children(func() {
				ui.Icon(icon).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Accent))
			})
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text(title).Style(s.FontWeight(s.Semibold))
				ui.Text(func() string {
					if p := override.Get(); p != "" {
						return "Tệp local: " + p
					}
					return detail()
				}).Style(mutedTextStyle)
			})
			ui.Row().Style(s.Gap(8), s.Shrink(0)).Children(func() {
				ui.Show(func() bool { return override.Get() != "" }, func() {
					ui.Button("Mặc định").OnClick(func() { override.Set("") })
				})
				ui.Button("Chọn file local...").Style(wizardBtnShadow).OnClick(func() {
					if dialogs.PickFile != nil {
						if p := dialogs.PickFile(pickTitle, exts); p != "" {
							override.Set(p)
						}
					}
				})
			})
		})
	}

	componentCard(
		IconDatabase,
		"PostgreSQL 18",
		pgOverride,
		func() string { return detection.Get().Postgres.Detail },
		"Chọn gói PostgreSQL 18 (.zip)",
		[]string{"zip"},
	)

	componentCard(
		IconServer,
		brand.Current().AppName+" Server",
		srvOverride,
		func() string { return detection.Get().Server.Detail },
		"Chọn open-pos.exe hoặc gói .zip",
		[]string{"exe", "zip"},
	)
}

func wizardStep3(
	displayName, loginCode, pin, confirmPin *ui.Signal[string],
	showPin *ui.Signal[bool],
	serverPortStr, pgPortStr *ui.Signal[string],
	lanEnabled, openFirewall *ui.Signal[bool],
	lanIP *ui.Signal[string],
	ipListSig *ui.Signal[[]string],
	advancedOpen *ui.Signal[bool],
	dbPassword *ui.Signal[string],
	showDBPass *ui.Signal[bool],
	errName, errCode, errPin, errConfirmPin, errPorts *ui.Signal[string],
) {
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Text("Cấu hình cửa hàng & mạng LAN").Style(pageTitleStyle)
		ui.Text("Thiết lập tài khoản Quản lý đầu tiên, cổng dịch vụ và truy cập nội bộ cho nhân viên.").Style(mutedTextStyle)
	})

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
	})

	Card(func() {
		ui.Text("Cổng & Mạng LAN").Style(sectionHeadStyle)
		ui.Row().Style(s.Gap(12), s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Width(160), s.Gap(4)).Children(func() {
				portLabel := "Cổng " + brand.Current().AppName
				ui.Text(portLabel).Style(labelStyle)
				ui.TextInput(serverPortStr).Label(portLabel).Style(s.Width(s.Fill))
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
	})
}

func wizardStep4(stepStates *ui.Signal[[]app.SetupStepState]) {
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Text("Đang khởi tạo hệ thống").Style(pageTitleStyle)
		ui.Text(fmt.Sprintf("Launcher đang cài đặt thành phần, khởi tạo PostgreSQL 18 và kích hoạt máy chủ %s.", brand.Current().AppName)).Style(mutedTextStyle)
	})

	Card(func() {
		ui.For(stepStates, func(st app.SetupStepState) int { return st.Index }, func(st app.SetupStepState) {
			ui.Column().Style(s.Gap(4), s.Padding(6, 0), s.Width(s.Fill)).Children(func() {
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
	})
}

func wizardFooter(
	step *ui.Signal[int],
	dataDir *ui.Signal[string],
	dirValidation *ui.Memo[workspace.ValidationResult],
	runningSetup *ui.Signal[bool],
	setupErr *ui.Signal[string],
	seedNetworkFromExisting func(string),
	validateAndStartStep3 func(),
	runPipeline func(),
) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Shrink(0),
		s.Padding(14, 32),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(s.Palette.Border),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
	).Children(func() {
		// Left area: context info on step 1, Back button on steps 2-4
		ui.Box().Children(func() {
			ui.Show(func() bool { return step.Get() == 1 }, func() {
				ui.Show(func() bool { return dirValidation.Get().Valid && dirValidation.Get().FreeBytes > 0 }, func() {
					ui.Text(func() string {
						return formatFreeGB(dirValidation.Get().FreeBytes)
					}).Style(monoTextStyle, s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
			})
			ui.Show(func() bool { return step.Get() == 2 }, func() {
				ui.Button("").Label("Quay lại").OnClick(func() { step.Set(1) }).Children(func() {
					ui.Icon(IconArrowLeft).Style(s.Width(14), s.Height(14))
					ui.Text("Quay lại")
				})
			})
			ui.Show(func() bool { return step.Get() == 3 }, func() {
				ui.Button("").Label("Quay lại").OnClick(func() { step.Set(2) }).Children(func() {
					ui.Icon(IconArrowLeft).Style(s.Width(14), s.Height(14))
					ui.Text("Quay lại")
				})
			})
			ui.Show(func() bool { return step.Get() == 4 && setupErr.Get() != "" && !runningSetup.Get() }, func() {
				ui.Button("Quay lại cấu hình").OnClick(func() { step.Set(3) })
			})
		})

		// Right area: Primary CTA
		ui.Box().Children(func() {
			ui.Show(func() bool { return step.Get() == 1 }, func() {
				ui.PrimaryButton("").Label("Tiếp tục").Style(wizardBtnShadow).Disabled(func() bool {
					return !dirValidation.Get().Valid
				}).OnClick(func() {
					seedNetworkFromExisting(dataDir.Peek())
					step.Set(2)
				}).Children(func() {
					ui.Text("Tiếp tục")
					ui.Icon(IconArrowRight).Style(s.Width(14), s.Height(14))
				})
			})
			ui.Show(func() bool { return step.Get() == 2 }, func() {
				ui.PrimaryButton("").Label("Tiếp tục").Style(wizardBtnShadow).OnClick(func() {
					step.Set(3)
				}).Children(func() {
					ui.Text("Tiếp tục")
					ui.Icon(IconArrowRight).Style(s.Width(14), s.Height(14))
				})
			})
			ui.Show(func() bool { return step.Get() == 3 }, func() {
				ui.PrimaryButton("").Label("Bắt đầu cài đặt").Style(wizardBtnShadow).OnClick(validateAndStartStep3).Children(func() {
					ui.Text("Bắt đầu cài đặt")
					ui.Icon(IconArrowRight).Style(s.Width(14), s.Height(14))
				})
			})
			ui.Show(func() bool { return step.Get() == 4 }, func() {
				ui.Show(func() bool { return setupErr.Get() != "" && !runningSetup.Get() }, func() {
					ui.PrimaryButton("Thử lại").Style(wizardBtnShadow).OnClick(runPipeline)
				}, func() {
					ui.Show(runningSetup.Get, func() {
						ui.Text("Đang khởi tạo...").Style(monoTextStyle, s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					})
				})
			})
		})
	})
}
