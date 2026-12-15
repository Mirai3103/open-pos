package app

import (
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/bootstrap"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/provision"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/sysnet"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

var openFirewallRule = sysnet.OpenFirewallRuleElevated

func (c *Coordinator) RunWizardSetup(ctx context.Context, in WizardInput, onStep func(SetupStepState)) error {
	report := func(idx int, title, status, detail string, prog float64) {
		if onStep != nil {
			onStep(SetupStepState{Index: idx, Title: title, Status: status, Detail: detail, Progress: prog})
		}
	}

	layout := workspace.NewLayout(in.DataDir)
	if err := layout.EnsureDirs(); err != nil {
		return err
	}

	det := provision.Detect(layout, c.hooks.ExeDir)
	pgOverride := in.PGLocalOverride
	if pgOverride == "" && det.Postgres.Kind == provision.SourceSibling {
		pgOverride = det.Postgres.LocalPath
	}
	srvOverride := in.ServerLocalOverride
	if srvOverride == "" && det.Server.Kind == provision.SourceSibling {
		srvOverride = det.Server.LocalPath
	}

	// Stage 1: Provision PG 18 & open-pos.exe.
	report(0, "Cài đặt PostgreSQL 18 & Open POS Server", "running", "Đang kiểm tra bộ cài...", 0.05)
	manifest := provision.DefaultManifest()
	if err := provision.ProvisionPostgres(ctx, http.DefaultClient, manifest, layout, pgOverride, func(p provision.Progress) {
		frac := 0.1
		if p.Total > 0 {
			frac = 0.05 + 0.45*float64(p.Downloaded)/float64(p.Total)
		}
		report(0, "Cài đặt PostgreSQL 18 & Open POS Server", "running", p.Stage, frac)
	}); err != nil {
		report(0, "Cài đặt PostgreSQL 18 & Open POS Server", "error", err.Error(), 0)
		return err
	}
	if err := provision.ProvisionServer(ctx, http.DefaultClient, manifest, layout, srvOverride, func(p provision.Progress) {
		frac := 0.6
		if p.Total > 0 {
			frac = 0.55 + 0.40*float64(p.Downloaded)/float64(p.Total)
		}
		report(0, "Cài đặt PostgreSQL 18 & Open POS Server", "running", p.Stage, frac)
	}); err != nil {
		report(0, "Cài đặt PostgreSQL 18 & Open POS Server", "error", err.Error(), 0)
		return err
	}
	report(0, "Cài đặt PostgreSQL 18 & Open POS Server", "done", "Đã sẵn sàng", 1)

	// Stage 2: initdb PostgreSQL 18.
	report(1, "Khởi tạo cơ sở dữ liệu PostgreSQL 18", "running", "Đang chạy initdb (UTF-8 / scram-sha-256)...", -1)
	cfg := config.Default()
	cfg.Postgres.Port = in.PGPort
	cfg.Server.Port = in.ServerPort
	cfg.Server.LANEnabled = in.LANEnabled
	cfg.Server.LANIP = in.LANIP

	cmdRunner := func(rctx context.Context, name string, args []string, env []string) ([]byte, error) {
		cmd := exec.CommandContext(rctx, name, args...)
		supervisor.HideConsoleWindow(cmd)
		if len(env) > 0 {
			cmd.Env = env
		}
		return cmd.CombinedOutput()
	}
	if err := bootstrap.InitPostgresCluster(ctx, cmdRunner, layout, cfg.Postgres.Port, cfg.Postgres.User, in.DBPassword); err != nil {
		report(1, "Khởi tạo cơ sở dữ liệu PostgreSQL 18", "error", err.Error(), 0)
		return err
	}
	report(1, "Khởi tạo cơ sở dữ liệu PostgreSQL 18", "done", "Cluster đã sẵn sàng", 1)

	// Stage 3: Write config + .env & attach supervisor.
	report(2, "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", "running", "Đang ghi launcher.json và .env...", -1)
	if err := config.Save(layout.ConfigFile, cfg); err != nil {
		report(2, "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", "error", err.Error(), 0)
		return err
	}
	if err := config.WriteServerEnv(layout.ServerEnvFile, cfg, layout.MediaDir, in.DBPassword); err != nil {
		report(2, "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", "error", err.Error(), 0)
		return err
	}
	if c.hooks.SetPref != nil {
		_ = c.hooks.SetPref(workspace.PrefKeyDataDir, layout.Root)
	}
	if err := c.attachSupervisor(layout, cfg); err != nil {
		report(2, "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", "error", err.Error(), 0)
		return err
	}
	if err := c.Services().Start(ctx, supervisor.ServicePostgres); err != nil {
		report(2, "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", "error", err.Error(), 0)
		return err
	}
	if err := bootstrap.EnsureDatabase(ctx, cmdRunner, layout, cfg.Postgres.Port, cfg.Postgres.User, in.DBPassword, cfg.Postgres.Database); err != nil {
		report(2, "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", "error", err.Error(), 0)
		return err
	}
	report(2, "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", "done", "Cơ sở dữ liệu cafe_pos đã sẵn sàng", 1)

	// Stage 4: Optional Windows Firewall rule (non-fatal if UAC cancelled).
	runFirewallStage(cfg.Server.Port, in, func(st SetupStepState) {
		if onStep != nil {
			onStep(st)
		}
	})

	// Stage 5: Start Open POS Server (runs embedded SQL migrations) & bootstrap Manager.
	report(4, "Khởi động Open POS Server & tạo Quản lý đầu tiên", "running", "Đang chạy migration và chờ /health...", -1)
	if err := c.Services().Start(ctx, supervisor.ServiceServer); err != nil {
		report(4, "Khởi động Open POS Server & tạo Quản lý đầu tiên", "error", err.Error(), 0)
		return err
	}
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", cfg.Server.Port)
	if err := bootstrap.BootstrapManager(ctx, http.DefaultClient, baseURL, in.Manager); err != nil {
		report(4, "Khởi động Open POS Server & tạo Quản lý đầu tiên", "error", err.Error(), 0)
		return err
	}
	report(4, "Khởi động Open POS Server & tạo Quản lý đầu tiên", "done", "Tài khoản Quản lý đã sẵn sàng!", 1)

	c.mu.Lock()
	c.mode = ModeControlPanel
	c.mu.Unlock()
	c.notifyChange()
	return nil
}

func runFirewallStage(serverPort int, in WizardInput, report func(SetupStepState)) {
	const title = "Cấu hình Windows Firewall cho mạng LAN"
	if in.OpenFirewall && in.LANEnabled {
		report(SetupStepState{Index: 3, Title: title, Status: "running", Detail: "Vui lòng xác nhận hộp thoại UAC nếu hiện ra...", Progress: -1})
		if err := openFirewallRule(serverPort); err != nil {
			report(SetupStepState{Index: 3, Title: title, Status: "warning", Detail: "Chưa mở Firewall (có thể mở lại ở mục Mạng LAN & QR).", Progress: 1})
		} else {
			time.Sleep(500 * time.Millisecond)
			report(SetupStepState{Index: 3, Title: title, Status: "done", Detail: fmt.Sprintf("Đã mở cổng TCP %d (Private)", serverPort), Progress: 1})
		}
	} else {
		report(SetupStepState{Index: 3, Title: title, Status: "done", Detail: "Bỏ qua theo tùy chọn", Progress: 1})
	}
}
