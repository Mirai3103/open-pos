package launcherui

import (
	"fmt"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	s "github.com/egoist/mygo/style"
)

type badgeTone int

const (
	toneMuted badgeTone = iota
	toneSuccess
	toneWarning
	toneDanger
	toneInfo
)

func toneColor(t badgeTone) s.Color {
	switch t {
	case toneSuccess:
		return s.Palette.Success
	case toneWarning:
		return s.Palette.Warning
	case toneDanger:
		return s.Palette.Danger
	case toneInfo:
		return s.Palette.Accent
	}
	return s.Palette.TextMuted
}

func backupKindLabel(k backup.Kind) string {
	switch k {
	case backup.KindManual:
		return "Thủ công"
	case backup.KindAuto:
		return "Tự động"
	case backup.KindPreStop:
		return "Trước khi dừng"
	case backup.KindSafety:
		return "An toàn"
	}
	return string(k)
}

func relativeAgo(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "vừa xong"
	case d < time.Hour:
		return fmt.Sprintf("%d phút trước", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d giờ trước", int(d.Hours()))
	}
	return fmt.Sprintf("%d ngày trước", int(d.Hours()/24))
}

func shortAgo(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "vừa xong"
	case d < time.Hour:
		return fmt.Sprintf("%dp trước", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dg trước", int(d.Hours()))
	}
	return fmt.Sprintf("%dn trước", int(d.Hours()/24))
}

const overdueSlack = 30 * time.Minute

func backupBadge(st app.BackupStatus, now time.Time) (string, badgeTone) {
	switch {
	case st.Restoring:
		return "Đang khôi phục…", toneWarning
	case st.Job != "":
		return "Đang sao lưu…", toneInfo
	case st.ConsecutiveFailures > 0 && st.LastError != "":
		return "Lỗi", toneDanger
	case !st.AutoEnabled:
		return "Tự động đang tắt", toneMuted
	case !st.HasLastSuccess:
		return "Chưa có bản sao lưu", toneWarning
	case !st.NextDue.IsZero() && now.After(st.NextDue.Add(overdueSlack)):
		return "Quá hạn", toneWarning
	}
	return "Đã sao lưu · " + relativeAgo(now, st.LastSuccess.CreatedAt), toneSuccess
}

func servicesHealthy(snap supervisor.SystemSnapshot) bool {
	return snap.Postgres.State == supervisor.StateRunning && snap.Postgres.Healthy &&
		snap.Server.State == supervisor.StateRunning && snap.Server.Healthy
}

func nextDueLabel(st app.BackupStatus, snap supervisor.SystemSnapshot, now time.Time) string {
	switch {
	case !st.AutoEnabled:
		return "Đang tắt"
	case !servicesHealthy(snap):
		return "Chờ dịch vụ chạy"
	case st.NextDue.IsZero() || !now.Before(st.NextDue):
		return "Sắp chạy"
	}
	d := st.NextDue.Sub(now).Round(time.Minute)
	h, m := int(d.Hours()), int(d.Minutes())%60
	if h == 0 {
		return fmt.Sprintf("sau %d phút", m)
	}
	return fmt.Sprintf("sau %d giờ %d phút", h, m)
}

func secondaryLabel(st app.BackupStatus) string {
	switch st.SecondaryState {
	case app.SecondaryOK:
		return "Đã đồng bộ"
	case app.SecondaryMissing:
		return "Không tìm thấy ổ"
	}
	return "Chưa cấu hình"
}

type restoreStepView struct {
	Index int
	Title string
	State string // "pending" | "running" | "done" | "failed"
}

var restoreStepTitles = []string{"Dừng Server", "Tạo bản an toàn", "Khôi phục dữ liệu", "Khôi phục ảnh", "Hoán đổi", "Khởi động & kiểm tra"}

func restoreStepIndex(stage backup.Stage) int {
	switch stage {
	case backup.StageStopServer:
		return 0
	case backup.StageSafety, backup.StagePrepare, backup.StageDump, backup.StageMedia, backup.StageVerify:
		return 1
	case backup.StageRestoreDB:
		return 2
	case backup.StageRestoreMedia:
		return 3
	case backup.StageSwap:
		return 4
	case backup.StageStartServer, backup.StageCommit:
		return 5
	}
	return 0
}

func buildRestoreSteps(idx int, failed bool) []restoreStepView {
	out := make([]restoreStepView, len(restoreStepTitles))
	for i, title := range restoreStepTitles {
		state := "pending"
		switch {
		case i < idx:
			state = "done"
		case i == idx:
			if failed {
				state = "failed"
			} else {
				state = "running"
			}
		}
		out[i] = restoreStepView{Index: i, Title: title, State: state}
	}
	return out
}

func restoreConfirmDetail(ins backup.Inspection) string {
	m := ins.Manifest
	appName := brand.Current().AppName
	lines := []string{
		"Thời điểm sao lưu: " + m.CreatedAt.In(time.Local).Format("15:04 02/01/2006"),
		"Loại: " + backupKindLabel(m.Kind),
		fmt.Sprintf("Phiên bản %s: %s", appName, valueOr(m.AppVersion, "không rõ")),
		fmt.Sprintf("Ảnh món: %d ảnh", m.MediaCount),
		"",
		"Dữ liệu phát sinh sau thời điểm này sẽ bị thay thế. Launcher sẽ tạo bản an toàn trước khi khôi phục.",
	}
	if ins.SchemaFromLiveDB {
		lines = append(lines, "", fmt.Sprintf("Không xác định chính xác phiên bản %s; nên cập nhật %s trước khi khôi phục.", appName, appName))
	}
	return strings.Join(lines, "\n")
}

func valueOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func confirmAction(d DialogHooks, title, message, detail, action string) bool {
	if d.ConfirmAction != nil {
		return d.ConfirmAction(title, message, detail, action)
	}
	if d.Confirm != nil {
		return d.Confirm(title, message, detail)
	}
	return false
}
