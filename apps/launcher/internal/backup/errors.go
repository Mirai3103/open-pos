package backup

import "errors"

// Sentinel errors returned across backup, archive verification, and restore flows.
var (
	ErrUnsupportedFormat      = errors.New("định dạng bản sao lưu không được hỗ trợ")
	ErrChecksumMismatch       = errors.New("bản sao lưu bị hỏng (sai mã kiểm tra)")
	ErrUnsafePath             = errors.New("bản sao lưu chứa đường dẫn không an toàn")
	ErrNewerSchema            = errors.New("bản sao lưu được tạo bởi Open POS mới hơn. Hãy cập nhật Open POS trước khi khôi phục")
	ErrUnknownInstalledSchema = errors.New("không xác định được phiên bản dữ liệu của Open POS đang cài")
	ErrMissingTools           = errors.New("thiếu công cụ PostgreSQL (pg_dump.exe, pg_restore.exe, psql.exe)")
	ErrPostgresNotRunning     = errors.New("cần bật PostgreSQL trước khi sao lưu")
	ErrInsufficientSpace      = errors.New("không đủ dung lượng đĩa")
	ErrVerifyFailed           = errors.New("bản sao lưu vừa tạo không vượt qua bước kiểm tra")
	ErrBusy                   = errors.New("đang có thao tác sao lưu hoặc khôi phục khác")
	ErrSafetyBackupFailed     = errors.New("không tạo được bản an toàn trước khi khôi phục")
	ErrRestoreRolledBack      = errors.New("khôi phục thất bại, đã quay về dữ liệu trước đó")
	ErrProtectedBackup        = errors.New("không thể xóa bản sao lưu thành công mới nhất")
)
