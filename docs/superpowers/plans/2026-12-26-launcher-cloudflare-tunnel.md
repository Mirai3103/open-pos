# Launcher Cloudflare Tunnel Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Bật truy cập từ Internet cho trang gọi món (và tùy chọn cả POS) ngay trong launcher bằng Cloudflare Tunnel.

**Architecture:** cloudflared → cổng lọc `127.0.0.1:<gateway_port>` trong launcher → server POS `127.0.0.1:<server.port>`. Package mới `internal/tunnel` chứa cổng lọc, xử lý cloudflared và vòng chạy lại; `internal/app` nối nó vào vòng đời Coordinator; `internal/ui` thêm thẻ ở trang Mạng LAN. Server tách bộ đếm đăng nhập cho request qua tunnel.

**Tech Stack:** Go 1.27, `net/http/httputil`, `golang.org/x/sys/windows` (DPAPI, Job Object), MyGo Native UI, Echo v4, cloudflared 2026.12.0.

**Spec:** `docs/superpowers/specs/2026-12-26-launcher-cloudflare-tunnel-design.md`

## Global Constraints

- Không thêm dependency Go mới.
- cloudflared `2026.12.0`: `https://github.com/cloudflare/cloudflared/releases/download/2026.12.0/cloudflared-windows-amd64.exe`, SHA256 `d0e5ea55d46d0d28e5b55029f5a960b08751594634eb75e43652aeeb0082bcba`.
- Mặc định: tắt, chỉ khách, `gateway_port` 8790. Cổng lọc chỉ nghe `127.0.0.1`.
- Header đánh dấu: `X-Open-POS-Tunnel: 1`.
- Token và tunnel secret không nằm trong dòng lệnh, biến môi trường, log, `launcher.json`, backup hay UI sau khi lưu.
- Câu chữ cho người dùng bằng tiếng Việt. Repo là public: fixture không được chứa tên miền, IP, tunnel ID, account ID thật.
- Một PR cuối cùng, mỗi task một commit, không thêm `Co-Authored-By`. Không commit `go.work.sum`, `skills-lock.json`, `.stitch/`, `.superpowers/run/`, `assets/` đang có sẵn trong working tree.
- Lệnh `go` chạy trong `apps/launcher` hoặc `apps/server` tương ứng.

## Review Focus

- **Đăng nhập bằng XML qua tunnel**: Echo bind được XML, còn bộ đếm chỉ đọc JSON nên rơi về khóa theo IP. Phải trả 400, không được thử PIN. (Task 1)
- **Đường dẫn mã hóa** (`/guest/%2e%2e/api/v1/staff`, `/guest%2f..%2fapi`) ở chế độ chỉ khách: không tới được server. (Task 2)
- **Tắt công tắc nhân viên khi long poll đang mở**: request mới bị chặn ngay; request cũ kết thúc trong tối đa 10 giây. (Task 2)
- **Bật/tắt nhanh khi cloudflared đang tải**: tải bị hủy, không có tiến trình nào chạy sau khi tắt. (Task 5)
- **Lưu trang Cài đặt bằng bản cấu hình cũ** sau khi bật tunnel: không làm tunnel tắt hoặc mở lại phần nhân viên. (Task 5)

---

### Task 1: Server tách đăng nhập qua tunnel

**Files:**
- Create: `apps/server/internal/auth/tunnel.go`
- Modify: `apps/server/internal/auth/routes.go`, `sign_in.go`, `list_identities.go`
- Test: `apps/server/internal/auth/tunnel_test.go`

**Interfaces:**
- Produces: `const TunnelHeader = "X-Open-POS-Tunnel"`; `func viaTunnel(c echo.Context) bool` (giá trị đúng bằng `1`); hai trường mới của `Slices`: `TunnelSignInLimiter` (5 lần/15 phút), `TunnelSignInDailyLimiter` (20 lần/24 giờ).

- [ ] **Step 1: Viết test**, dùng Echo với `Slices` và querier giả theo mẫu trong `handlers_test.go`:
  - `TestTunnelSignIn_DoesNotLockLAN`: 5 lần sai mã `QL01` qua tunnel trả 401, lần 6 trả 429; ngay sau đó đăng nhập đúng `QL01` không có header trả 200.
  - `TestLANSignIn_DoesNotLockTunnel`: chiều ngược lại.
  - `TestTunnelSignIn_DailyCap`: với bộ đếm 15 phút được nới bằng `NewRateLimiter(1000, time.Minute)`, lần sai thứ 21 trả 429.
  - `TestTunnelSignIn_SuccessResetsOnlyTunnelCounters`: 4 lần sai mỗi kênh, đăng nhập đúng qua tunnel, sau đó LAN chỉ còn đúng 1 lần thử.
  - `TestTunnelSignIn_RejectsNonJSON`: body XML hợp lệ với `Content-Type: application/xml` trả 400, querier không được gọi. JSON thiếu `login_code` cũng trả 400.
  - `TestTunnelIdentities_Empty`: có header trả 200 với `data` là `[]` và không gọi querier; không có header vẫn trả danh sách.
- [ ] **Step 2: Chạy, thấy fail.** `go test ./internal/auth/ -run Tunnel -v`
- [ ] **Step 3: Cài đặt.** Một middleware cho `/auth/sign-in` chọn bộ đếm theo `viaTunnel`; qua tunnel phải `Allow` ở cả hai bộ đếm tunnel. `HandleHTTP` khi thành công chỉ `Reset` bộ đếm của kênh hiện tại. Đăng ký cleanup của hai bộ đếm mới vào `stopCleanup`. Khóa `RateLimiter` theo `signInRateLimitKey`.
- [ ] **Step 4: Chạy toàn package, thấy pass.** `go test ./internal/auth/`
- [ ] **Step 5: Commit.** `feat(auth): isolate tunnel sign-in attempts from LAN`

### Task 2: Cổng lọc

**Files:**
- Create: `apps/launcher/internal/tunnel/gateway.go`
- Test: `apps/launcher/internal/tunnel/gateway_test.go`

**Interfaces:**
- Produces:
  - `type GatewayOptions struct { ServerPort func() int; ExposeStaff func() bool }`
  - `func NewGatewayHandler(opts GatewayOptions) http.Handler`
  - `type Gateway struct`; `func StartGateway(port int, opts GatewayOptions) (*Gateway, error)`; `func (g *Gateway) Addr() string`; `func (g *Gateway) Close() error`
  - `var ErrGatewayPortBusy error`

- [ ] **Step 1: Viết test** với `httptest.Server` làm server POS, ghi lại request nhận được:
  - `TestGateway_PathPolicy`, gửi raw path qua `net.Dial` để client không tự chuẩn hóa:

| Path | Chỉ khách | Cả nhân viên |
|---|---|---|
| `/guest`, `/guest/t/abc`, `/api/v1/guest/t/abc/menu`, `/media/a.jpg` | qua | qua |
| `/`, `/health`, `/auth/login`, `/api/v1/auth/identities`, `/api/v1/guest-orders`, `/guestx`, `/API/v1/guest/t/a` | 404 | qua |
| `/api/v1/auth/bootstrap`, `/api/v1/auth/bootstrap/`, `/swagger/index.html` | 404 | 404 |
| `/guest/../api/v1/staff`, `/guest/%2e%2e/api/v1/staff`, `/guest%2f..%2fapi`, `/guest/%5c..%5capi`, `//api/v1/auth/bootstrap` | 404 | 404 |

  - `TestGateway_OverwritesForwardingHeaders`: client gửi giả `X-Forwarded-For`, `X-Forwarded-Host`, `X-Real-IP`, `Forwarded`, `X-Open-POS-Tunnel: 0`, cùng `CF-Connecting-IP: 203.0.113.9`. Server nhận `X-Forwarded-For` và `X-Real-IP` đúng bằng `203.0.113.9`, `X-Forwarded-Proto: https`, `X-Open-POS-Tunnel: 1`, không có `Forwarded`; `Host` giữ nguyên tên miền.
  - `TestGateway_MissingOrInvalidCFIP`: IP rơi về `127.0.0.1`.
  - `TestGateway_ToggleAppliesToNextRequest`: đổi `ExposeStaff` từ true sang false, `/` đổi từ 200 sang 404 mà không khởi động lại.
  - `TestGateway_LongPollPasses`: server trả sau 2 giây, client nhận đủ.
  - `TestGateway_ServerDown`: trả 503, body chứa `Quán tạm thời chưa kết nối được. Vui lòng thử lại sau.`
  - `TestStartGateway_LoopbackOnlyAndBusy`: `Addr()` bắt đầu bằng `127.0.0.1:`; mở lần hai cùng cổng trả `ErrGatewayPortBusy`.
- [ ] **Step 2: Chạy, thấy fail.** `go test ./internal/tunnel/ -run Gateway -v`
- [ ] **Step 3: Cài đặt** bằng `httputil.ReverseProxy` với `Rewrite`. Từ chối trước khi so khớp nếu `EscapedPath()` (chữ thường) chứa `%2f`, `%5c`, `\`, `//`, hoặc `path.Clean(URL.Path)` khác `URL.Path` sau khi bỏ một dấu `/` cuối. Đặt `ReadHeaderTimeout` 10 giây, không đặt `WriteTimeout`.
- [ ] **Step 4: Chạy, thấy pass.**
- [ ] **Step 5: Commit.** `feat(launcher): add tunnel gateway limiting public paths`

### Task 3: Token, cấu hình và log của cloudflared

**Files:**
- Create: `apps/launcher/internal/tunnel/cloudflared.go`, `apps/launcher/internal/tunnel/testdata/{quick,named-online,bad-token,origin-down}.log`
- Test: `apps/launcher/internal/tunnel/cloudflared_test.go`

**Interfaces:**
- Produces:
  - `type Credentials struct { AccountTag, TunnelID, TunnelSecret string }` có `String()` và `GoString()` chỉ in `TunnelID`
  - `func DecodeToken(token string) (Credentials, error)`; `var ErrInvalidToken error`
  - `func CredentialsJSON(c Credentials) ([]byte, error)`
  - `func ConfigYAML(c Credentials, credentialsPath string, gatewayPort int) string`
  - `func NamedArgs(configPath string) []string`; `func QuickArgs(gatewayPort int) []string`
  - `type EventKind int`: `EventRegistered`, `EventLost`, `EventQuickURL`, `EventFatal`, `EventTransient`; `type Event struct { Kind EventKind; Conn int; Text string }`; `func ClassifyLine(line string) (Event, bool)`
  - `func FriendlyError(raw string) string`

- [ ] **Step 1: Chép fixture** từ log cloudflared của dự án tham chiếu. Thay tên miền bằng `order.example.com`, tunnel/connector ID bằng `11111111-2222-3333-4444-555555555555`, IP bằng `198.51.100.10`, tên quick tunnel bằng `demo-words-here.trycloudflare.com`, đường dẫn máy bằng `C:\OpenPOS`. Đọc lại từng file để chắc không còn dữ liệu thật.
- [ ] **Step 2: Viết test**, chuyển từ các test trong dự án tham chiếu (cùng đầu vào và kết quả, đổi sang fixture đã sửa):
  - Token: base64 chuẩn/URL-safe, có/không padding; rỗng, rác, thiếu `s` đều trả `ErrInvalidToken`; `fmt.Sprintf("%v %+v %#v", c, c, c)` không chứa secret.
  - YAML: đúng cổng, đường dẫn Windows trong nháy đơn, `no-autoupdate: true`, không chứa secret, tunnel ID có xuống dòng vẫn nằm trong chuỗi.
  - Args: `tunnel --config <yml> --loglevel info run` và `tunnel --no-autoupdate --loglevel info --url http://127.0.0.1:8790`.
  - Log: quick cho `QuickURL` rồi `Registered(0)`; named cho đúng 4 `Registered`; bad-token cho `Fatal`; origin-down không cho sự kiện nào; `dest=.../1429` không phải lỗi; `api.trycloudflare.com` không phải địa chỉ được cấp; 429 khi xin quick tunnel là `Fatal`.
- [ ] **Step 3: Chạy, thấy fail.** `go test ./internal/tunnel/ -run "Token|YAML|Args|Classify|Friendly" -v`
- [ ] **Step 4: Cài đặt.** Câu lỗi cố định:
  - Token: `Cloudflare từ chối token. Hãy kiểm tra token hoặc tạo lại tunnel.`
  - Quick: `Cloudflare chưa cấp được địa chỉ tạm. Sẽ thử lại.`
  - Mạng: `Không kết nối được tới Cloudflare. Kiểm tra Internet hoặc tường lửa cổng 7844 (UDP và TCP).`
  - `ErrInvalidToken`: `Token Cloudflare Tunnel không hợp lệ.`
- [ ] **Step 5: Chạy, thấy pass. Commit.** `feat(launcher): parse cloudflared tokens, config and logs`

### Task 4: Tải, bí mật và vòng chạy cloudflared

**Files:**
- Create: `apps/launcher/internal/tunnel/{binary.go,secret.go,secret_windows.go,secret_other.go,runner.go}`
- Create: `apps/launcher/internal/supervisor/jobproc.go`
- Modify: `apps/launcher/internal/workspace/workspace.go`
- Test: `apps/launcher/internal/tunnel/{binary_test.go,secret_test.go,runner_test.go}`

**Interfaces:**
- Consumes: Task 3; `provision.DownloadWithSHA256`; `config.WriteFileAtomic`.
- Produces:
  - `Layout` thêm `TunnelDir` (`runtime/tunnel`), `CloudflaredExe`, `TunnelTokenFile` (`token.dat`), `TunnelConfigFile` (`cloudflared.yml`), `TunnelCredentialsFile` (`credentials.json`)
  - `func supervisor.StartInJob(cmd *exec.Cmd) (closeJob func() error, err error)`: ẩn cửa sổ, `Start`, gán job; gán lỗi thì kill và trả lỗi
  - `type Binary struct { URL, SHA256 string }`; `func DefaultBinary() Binary`; `func EnsureBinary(ctx context.Context, client *http.Client, b Binary, exe string, onProgress func(done, total int64)) error`
  - `func SaveToken(path, token string) error`; `func LoadToken(path string) (token string, ok bool, err error)`; `func DeleteToken(path string) error`; `var ErrTokenUnreadable error`
  - `type State string`: `StateOff`, `StateDownloading`, `StateConnecting`, `StateOnline`, `StateError`
  - `type RunStatus struct { State State; PublicURL string; Temporary bool; Message string; Downloaded, Total int64 }`
  - `type RunSpec struct { Exe, ConfigFile, CredentialsFile, Token, Hostname string; GatewayPort int }`
  - `type StartFunc func(exe string, args []string, onLine func(string)) (stop func() error, done <-chan error, err error)`
  - `type Runner struct { Start StartFunc; RetryBase, RetryMax, StableAfter time.Duration }`; `func (r *Runner) Run(ctx context.Context, spec RunSpec, onStatus func(RunStatus)) error` chạy tới khi `ctx` hủy hoặc lỗi token
  - `func CleanRuntimeFiles(configFile, credentialsFile string) error`

- [ ] **Step 1: Viết test:**
  - `TestEnsureBinary_*`: tải và đổi tên; file có sẵn đúng hash thì không gọi mạng; file có sẵn sai hash thì tải lại; tải sai hash thì trả `provision.ErrChecksumMismatch` và không để lại exe hay `.part`.
  - `TestToken_RoundTripEncrypted`: đọc lại đúng, file trên đĩa không chứa token; thiếu file trả `ok=false, err=nil`; file hỏng trả `ErrTokenUnreadable`.
  - `TestRunner_*` với `StartFunc` giả: quick chỉ `Online` khi có cả URL và `Registered`; named có `PublicURL` `https://<hostname>`; mất hết kết nối về `Connecting`; `Transient` khi đang `Online` không đổi trạng thái; token `Fatal` thì gọi `stop`, trả lỗi, không chạy lại; quick 429 thì chạy lại; tiến trình chết thì chờ 1x, 2x, 4x `RetryBase`, chặn ở `RetryMax`, chạy lâu hơn `StableAfter` thì về 1x; hủy `ctx` thì `stop` được gọi, `done` đã xong và file credentials không còn trước khi `Run` trả về.
  - `TestRunner_NoSecretInArgs`: args không chứa token hay secret.
- [ ] **Step 2: Chạy, thấy fail.** `go test ./internal/tunnel/`
- [ ] **Step 3: Cài đặt.** DPAPI qua `windows.CryptProtectData`/`CryptUnprotectData` với `CRYPTPROTECT_UI_FORBIDDEN`; `secret_other.go` trả lỗi "chỉ hỗ trợ Windows" và test mã hóa có build tag windows. Mặc định `RetryBase` 5 giây, `RetryMax` 60 giây, `StableAfter` 5 phút. Credentials ghi bằng `WriteFileAtomic` quyền `0o600`. Dòng log của cloudflared ghi qua `slog` mức debug sau khi thay token và secret bằng `<đã ẩn>`.
- [ ] **Step 4: Chạy, thấy pass.** `go test ./internal/tunnel/ ./internal/supervisor/ ./internal/workspace/`
- [ ] **Step 5: Commit.** `feat(launcher): run pinned cloudflared with encrypted token`

### Task 5: Cấu hình và vòng đời trong Coordinator

**Files:**
- Create: `apps/launcher/internal/app/tunnel.go`
- Modify: `apps/launcher/internal/config/config.go`, `internal/app/coordinator.go`, `internal/app/uninstall.go`, `internal/uninstall/plan.go`
- Test: `apps/launcher/internal/app/tunnel_test.go`, `internal/config/config_test.go`, `internal/uninstall/uninstall_test.go`

**Interfaces:**
- Consumes: Task 2 và 4.
- Produces:
  - `type config.TunnelConfig struct { Enabled bool "enabled"; ExposeStaff bool "expose_staff"; Hostname string "hostname"; GatewayPort int "gateway_port" }` (chuỗi là JSON tag); `Config.Tunnel` với tag `tunnel`; `func config.DefaultTunnel() TunnelConfig`; `func config.NormalizeHostname(raw string) (string, error)`
  - `type app.TunnelStatus struct { tunnel.RunStatus; HasToken bool }`
  - `func (c *Coordinator) TunnelStatus() TunnelStatus`
  - `func (c *Coordinator) SetTunnelEnabled(ctx context.Context, on bool) error`
  - `func (c *Coordinator) SetTunnelExposeStaff(ctx context.Context, on bool) error`
  - `func (c *Coordinator) SaveTunnelCredentials(ctx context.Context, token, hostname string) error`; token rỗng nghĩa là giữ token cũ và chỉ đổi tên miền
  - `func (c *Coordinator) ClearTunnelCredentials(ctx context.Context) error`

- [ ] **Step 1: Viết test config:** file cũ không có `tunnel` đọc ra mặc định `{false, false, "", 8790}`; `gateway_port` trùng cổng server hoặc PostgreSQL thì `Validate` lỗi; `NormalizeHostname` nhận `https://Order.Quan.vn/` thành `order.quan.vn`, từ chối rỗng, có path, có cổng, IP, và `localhost`.
- [ ] **Step 2: Viết test controller** với runner và gateway giả (seam trên controller như `newEngine` của updater):
  - Bật thì mở gateway rồi chạy runner; tắt thì runner dừng trước, gateway đóng sau.
  - Mở workspace có `enabled: true` thì tự chạy, không cần server POS đang chạy; file credentials sót lại được dọn.
  - Bật/tắt 20 lần liên tiếp: không bao giờ có hơn một runner, kết thúc ở tắt thì không còn runner. Tắt khi đang tải thì hủy tải.
  - `SetTunnelExposeStaff` không khởi động lại runner và có hiệu lực qua `GatewayOptions.ExposeStaff`; lưu file lỗi khi tắt công tắc thì vẫn chặn trong bộ nhớ và trả lỗi.
  - `ApplySettings` với bản config cũ giữ nguyên `Tunnel` hiện tại.
  - Lưu token cần hostname hợp lệ; lưu khi đang bật thì chạy lại; token sai không ghi đè token cũ; không đọc được token thì `StateError` với `Hãy nhập lại token Cloudflare trên máy này.` và không rơi sang quick tunnel.
  - `ErrGatewayPortBusy` cho `StateError` kèm số cổng.
  - `SwitchDataDir`, `Uninstall` và `Shutdown` đều dừng tunnel; `SwitchDataDir`/`Uninstall` thất bại sớm thì tunnel chạy lại.
- [ ] **Step 3: Viết test gỡ cài đặt:** giữ dữ liệu vẫn xóa `TunnelDir`.
- [ ] **Step 4: Chạy, thấy fail.** `go test ./internal/app/ ./internal/config/ ./internal/uninstall/`
- [ ] **Step 5: Cài đặt.** Controller theo mẫu `updateController`; mọi thay đổi config đi qua `acquireOps` và chỉ sửa `Tunnel`. `applySettingsLocked` đặt `newCfg.Tunnel = oldCfg.Tunnel` cạnh dòng giữ `ServiceMode`. Start sau `c.updater.start()` trong `openExistingWorkspaceLocked`; stop trong `openExistingWorkspaceLocked`, `detachSupervisor`, `Shutdown` và đường gỡ cài đặt.
- [ ] **Step 6: Chạy, thấy pass, kèm race.** `go test ./internal/...` và `go test -race ./internal/app/ ./internal/tunnel/` (bỏ qua `-race` nếu máy không có cgo và ghi rõ trong báo cáo)
- [ ] **Step 7: Commit.** `feat(launcher): manage Cloudflare Tunnel lifecycle`

### Task 6: Thẻ "Truy cập từ Internet"

**Files:**
- Create: `apps/launcher/internal/ui/lan_tunnel.go`
- Modify: `apps/launcher/internal/ui/lan.go` (gọi thẻ sau thẻ địa chỉ LAN), `internal/ui/shell.go`
- Test: `apps/launcher/internal/ui/lan_tunnel_test.go`

**Interfaces:**
- Consumes: API Coordinator của Task 5.
- Produces: `func tunnelCard(coord *app.Coordinator, cfgSig *ui.Signal[config.Config], tunnelSig *ui.Signal[app.TunnelStatus], dialogs DialogHooks)`; `func tunnelStateText(st app.TunnelStatus) string`

- [ ] **Step 1: Đọc** `apps/launcher/AGENTS.md` và skill `mygo-skills` trước khi viết UI.
- [ ] **Step 2: Viết test** bằng `ui.NewTester` như `shell_test.go`:
  - `tunnelStateText`: `Đang tắt`, `Đang tải cloudflared (40%)`, `Đang kết nối...`, `Đã kết nối · tên miền cố định`, `Đã kết nối · địa chỉ tạm`, và lỗi hiện `Message`.
  - Địa chỉ tạm hiện `Địa chỉ này đổi mỗi lần chạy lại, đừng dùng để in QR dán bàn.`; tên miền cố định thì không.
  - Bật công tắc `Mở cả trang nhân viên (POS)` gọi `dialogs.Confirm` có `Ai có địa chỉ này đều thấy trang đăng nhập. Quản lý nên dùng PIN 8 số.`; từ chối thì config không đổi và công tắc về tắt. Tắt thì không hỏi.
  - Sau khi lưu, token không có trong `Texts()` và ô nhập được xóa trắng; chỉ hiện `••••••••`.
  - Hiện `Dịch vụ trên Cloudflare trỏ về http://127.0.0.1:8790`.
  - Chép và QR chỉ bật khi `Online`, dùng `PublicURL`.
- [ ] **Step 3: Chạy, thấy fail.** `go test ./internal/ui/ -run Tunnel -v`
- [ ] **Step 4: Cài đặt** theo sketch trong spec, dùng `Card`, `SettingSwitchRow`, `FieldError` và `sysnet.GenerateLocalAccessQR`. Chế độ chỉ khách có thêm dòng `Dán địa chỉ này vào ô địa chỉ khi in QR bàn trong POS.` Gọi Coordinator trong goroutine và cập nhật signal qua `c.Post`.
- [ ] **Step 5: Chạy, thấy pass.** `go test ./internal/ui/ && go tool mygo vet`
- [ ] **Step 6: Commit.** `feat(launcher): add Internet access card`

### Task 7: Tài liệu và kiểm tra thật

**Files:**
- Modify: `spec/decisions.md` (ADR-080), `docs/operations/deployment.md`

- [ ] **Step 1: Viết ADR-080** "Launcher exposes the POS through a filtering gateway and Cloudflare Tunnel": bổ sung ADR-075, ghi lý do chọn cổng lọc, bộ đếm đăng nhập riêng, và hai cách bị loại trong spec.
- [ ] **Step 2: Viết hướng dẫn** trong `deployment.md`: địa chỉ tạm; tên miền cố định bằng CLI (`cloudflared tunnel create`, `route dns`, `token`) và dashboard (public hostname trỏ `http://127.0.0.1:8790`); công tắc nhân viên; launcher phải đang mở; cập nhật server cùng launcher trước khi mở phần nhân viên.
- [ ] **Step 3: Chạy toàn bộ kiểm tra.** Launcher: `go test ./... && go tool mygo vet && go build ./...`. Server: `go test ./... && go vet ./...`.
- [ ] **Step 4: Thử thật bằng quick tunnel:** bật trong launcher, từ ngoài gọi `<url>/guest/` được 200, `<url>/` và `<url>/api/v1/auth/identities` được 404; bật phần nhân viên thì `/` được 200, `identities` rỗng, `bootstrap` 404; tắt lại thì `/` về 404; đóng launcher thì không còn `cloudflared.exe`. Ghi kết quả vào mô tả PR.
- [ ] **Step 5: Ghi rõ phần chưa thử** vì cần tài khoản Cloudflare của chủ repo: tên miền cố định bằng CLI và bằng dashboard. Nếu tunnel dashboard không chạy được với file credentials, bỏ hướng dẫn dashboard.
- [ ] **Step 6: Commit.** `docs: document Cloudflare Tunnel access`
