package backup

import (
	"errors"
	"fmt"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
)

// Sentinel errors returned across backup, archive verification, and restore flows.
var (
	ErrUnsupportedFormat      = errors.New("định dạng bản sao lưu không được hỗ trợ")
	ErrChecksumMismatch       = errors.New("bản sao lưu bị hỏng (sai mã kiểm tra)")
	ErrUnsafePath             = errors.New("bản sao lưu chứa đường dẫn không an toàn")
	ErrNewerSchema            = fmt.Errorf("bản sao lưu được tạo bởi %s mới hơn. Hãy cập nhật %s trước khi khôi phục", brand.Current().AppName, brand.Current().AppName)
	ErrUnknownInstalledSchema = fmt.Errorf("không xác định được phiên bản dữ liệu của %s đang cài", brand.Current().AppName)
	ErrMissingTools           = errors.New("thiếu công cụ PostgreSQL (pg_dump.exe, pg_restore.exe, psql.exe)")
	ErrPostgresNotRunning     = errors.New("cần bật PostgreSQL trước khi sao lưu")
	ErrInsufficientSpace      = errors.New("không đủ dung lượng đĩa")
	ErrVerifyFailed           = errors.New("bản sao lưu vừa tạo không vượt qua bước kiểm tra")
	ErrBusy                   = errors.New("đang có thao tác sao lưu hoặc khôi phục khác")
	ErrSafetyBackupFailed     = errors.New("không tạo được bản an toàn trước khi khôi phục")
	ErrRestoreRolledBack      = errors.New("khôi phục thất bại, đã quay về dữ liệu trước đó")
	ErrProtectedBackup        = errors.New("không thể xóa bản sao lưu thành công mới nhất")
)
