package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/bootstrap"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/provision"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/sysnet"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

var (
	openFirewallRule     = sysnet.OpenFirewallRuleElevated
	checkFirewallRule    = sysnet.CheckFirewallRule
	firewallPollInterval = 300 * time.Millisecond
	firewallPollTimeout  = 5 * time.Second
)

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

// resolveWizardSetup derives the config to persist and the database password
// to use, never replacing the password of an existing PostgreSQL cluster.
func resolveWizardSetup(layout workspace.Layout, in WizardInput) (config.Config, string, error) {
	hasPG := fileExists(filepath.Join(layout.PGDataDir, "PG_VERSION"))
	hasConfig := fileExists(layout.ConfigFile)
	hasEnv := fileExists(layout.ServerEnvFile)

	cfg := config.Default()
	if hasConfig {
		loaded, err := config.Load(layout.ConfigFile)
		if err != nil {
			return config.Config{}, "", fmt.Errorf("không thể đọc cấu hình hiện có: %s", config.RedactSecrets(err.Error()))
		}
		cfg = loaded
	}
	cfg.Postgres.Port = in.PGPort
	cfg.Server.Port = in.ServerPort
	cfg.Server.LANEnabled = in.LANEnabled
	cfg.Server.LANIP = in.LANIP

	dbPassword := in.DBPassword
	if hasPG {
		if hasEnv {
			pw, err := config.ReadDBPassword(layout.ServerEnvFile)
			if err != nil {
				return config.Config{}, "", fmt.Errorf("không thể đọc mật khẩu cơ sở dữ liệu từ tệp .env hiện có; hãy khôi phục tệp .env hoặc mở lại dữ liệu cũ đúng cách: %s", config.RedactSecrets(err.Error()))
			}
			dbPassword = pw
		} else if hasConfig {
			return config.Config{}, "", fmt.Errorf("phát hiện cơ sở dữ liệu PostgreSQL hiện có nhưng thiếu tệp .env; hãy khôi phục tệp .env hoặc mở lại dữ liệu cũ đúng cách")
		}
	}
	if dbPassword == "" {
		return config.Config{}, "", fmt.Errorf("mật khẩu cơ sở dữ liệu là bắt buộc")
	}
	if err := cfg.Validate(); err != nil {
		return config.Config{}, "", err
	}
	return cfg, dbPassword, nil
}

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

	cfg, dbPassword, err := resolveWizardSetup(layout, in)
	if err != nil {
		slog.Error("wizard setup rejected", "error", config.RedactSecrets(err.Error()))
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
		slog.Error("wizard stage 1 failed", "component", "postgres", "error", config.RedactSecrets(err.Error()))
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
		slog.Error("wizard stage 1 failed", "component", "server", "error", config.RedactSecrets(err.Error()))
		report(0, "Cài đặt PostgreSQL 18 & Open POS Server", "error", err.Error(), 0)
		return err
	}
	report(0, "Cài đặt PostgreSQL 18 & Open POS Server", "done", "Đã sẵn sàng", 1)

	// Stage 2: initdb PostgreSQL 18.
	report(1, "Khởi tạo cơ sở dữ liệu PostgreSQL 18", "running", "Đang chạy initdb (UTF-8 / scram-sha-256)...", -1)

	cmdRunner := func(rctx context.Context, name string, args []string, env []string) ([]byte, error) {
		cmd := exec.CommandContext(rctx, name, args...)
		supervisor.HideConsoleWindow(cmd)
		if len(env) > 0 {
			cmd.Env = env
		}
		return cmd.CombinedOutput()
	}
	if err := bootstrap.InitPostgresCluster(ctx, cmdRunner, layout, cfg.Postgres.Port, cfg.Postgres.User, dbPassword); err != nil {
		slog.Error("wizard stage 2 failed", "error", config.RedactSecrets(err.Error()))
		report(1, "Khởi tạo cơ sở dữ liệu PostgreSQL 18", "error", err.Error(), 0)
		return err
	}
	report(1, "Khởi tạo cơ sở dữ liệu PostgreSQL 18", "done", "Cluster đã sẵn sàng", 1)

	// Stage 3: Write config + .env & attach supervisor.
	report(2, "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", "running", "Đang ghi launcher.json và .env...", -1)
	if err := openWorkspaceLog(layout.LauncherLog); err != nil {
		slog.Warn("không mở được launcher.log", "error", config.RedactSecrets(err.Error()))
	}
	if err := config.Save(layout.ConfigFile, cfg); err != nil {
		slog.Error("wizard stage 3 failed", "error", config.RedactSecrets(err.Error()))
		report(2, "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", "error", err.Error(), 0)
		return err
	}
	if err := writeServerEnv(layout.ServerEnvFile, cfg, layout.MediaDir, dbPassword); err != nil {
		slog.Error("wizard stage 3 failed", "error", config.RedactSecrets(err.Error()))
		report(2, "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", "error", err.Error(), 0)
		return err
	}
	if c.hooks.SetPref != nil {
		if err := c.hooks.SetPref(workspace.PrefKeyDataDir, layout.Root); err != nil {
			slog.Warn("không lưu được thư mục dữ liệu", "error", config.RedactSecrets(err.Error()))
		}
	}
	if err := c.attachSupervisor(layout, cfg); err != nil {
		slog.Error("wizard stage 3 failed", "error", config.RedactSecrets(err.Error()))
		report(2, "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", "error", err.Error(), 0)
		return err
	}
	if err := c.Services().Start(ctx, supervisor.ServicePostgres); err != nil {
		slog.Error("wizard stage 3 failed", "error", config.RedactSecrets(err.Error()))
		report(2, "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", "error", err.Error(), 0)
		return err
	}
	if err := bootstrap.EnsureDatabase(ctx, cmdRunner, layout, cfg.Postgres.Port, cfg.Postgres.User, dbPassword, cfg.Postgres.Database); err != nil {
		slog.Error("wizard stage 3 failed", "error", config.RedactSecrets(err.Error()))
		report(2, "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", "error", err.Error(), 0)
		return err
	}
	report(2, "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", "done", "Cơ sở dữ liệu cafe_pos đã sẵn sàng", 1)

	// Stage 4: Optional Windows Firewall rule (non-fatal if UAC cancelled).
	runFirewallStage(ctx, cfg.Server.Port, in, func(st SetupStepState) {
		if onStep != nil {
			onStep(st)
		}
	})

	// Stage 5: Start Open POS Server (runs embedded SQL migrations) & bootstrap Manager.
	report(4, "Khởi động Open POS Server & tạo Quản lý đầu tiên", "running", "Đang chạy migration và chờ /health...", -1)
	if err := c.Services().Start(ctx, supervisor.ServiceServer); err != nil {
		slog.Error("wizard stage 5 failed", "error", config.RedactSecrets(err.Error()))
		report(4, "Khởi động Open POS Server & tạo Quản lý đầu tiên", "error", err.Error(), 0)
		return err
	}
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", cfg.Server.Port)
	if err := bootstrap.BootstrapManager(ctx, http.DefaultClient, baseURL, in.Manager); err != nil {
		slog.Error("wizard stage 5 failed", "error", config.RedactSecrets(err.Error()))
		report(4, "Khởi động Open POS Server & tạo Quản lý đầu tiên", "error", err.Error(), 0)
		return err
	}
	report(4, "Khởi động Open POS Server & tạo Quản lý đầu tiên", "done", "Tài khoản Quản lý đã sẵn sàng!", 1)

	c.mu.Lock()
	c.mode = ModeControlPanel
	c.mu.Unlock()
	slog.Info("wizard setup complete", "root", layout.Root)
	c.notifyChange()
	return nil
}

func runFirewallStage(ctx context.Context, serverPort int, in WizardInput, report func(SetupStepState)) {
	const title = "Cấu hình Windows Firewall cho mạng LAN"
	if !(in.OpenFirewall && in.LANEnabled) {
		report(SetupStepState{Index: 3, Title: title, Status: "done", Detail: "Bỏ qua theo tùy chọn", Progress: 1})
		return
	}
	report(SetupStepState{Index: 3, Title: title, Status: "running", Detail: "Vui lòng xác nhận hộp thoại UAC nếu hiện ra...", Progress: -1})
	if err := openFirewallRule(serverPort); err != nil {
		report(SetupStepState{Index: 3, Title: title, Status: "warning", Detail: "Chưa mở Firewall (có thể mở lại ở mục Mạng LAN & QR).", Progress: 1})
		return
	}
	deadline := time.Now().Add(firewallPollTimeout)
	observed := false
	for {
		if ok, _ := checkFirewallRule(ctx, serverPort); ok {
			observed = true
			break
		}
		if ctx.Err() != nil {
			break
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			break
		}
		wait := firewallPollInterval
		if wait > remaining {
			wait = remaining
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			goto done
		case <-timer.C:
		}
	}
done:
	if observed {
		report(SetupStepState{Index: 3, Title: title, Status: "done", Detail: fmt.Sprintf("Đã mở cổng TCP %d (Private)", serverPort), Progress: 1})
		return
	}
	report(SetupStepState{Index: 3, Title: title, Status: "warning", Detail: fmt.Sprintf("Đã gửi yêu cầu mở cổng TCP %d nhưng chưa xác nhận được rule Firewall; hãy kiểm tra lại ở mục Mạng LAN & QR.", serverPort), Progress: 1})
}
