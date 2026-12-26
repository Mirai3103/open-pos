package updater

import "errors"

// Sentinel errors returned across release discovery, staging, verification,
// swap, and rollback flows.
var (
	ErrNoUpdateAvailable  = errors.New("không có bản cập nhật mới")
	ErrSchemaDowngrade    = errors.New("phiên bản này dùng lược đồ cơ sở dữ liệu cũ hơn dữ liệu hiện tại; không thể cài lùi")
	ErrInvalidPackage     = errors.New("gói cập nhật không hợp lệ")
	ErrChecksumMismatch   = errors.New("tệp cập nhật bị hỏng (sai mã kiểm tra SHA-256)")
	ErrVersionMismatch    = errors.New("phiên bản tệp thực thi không khớp với bản phát hành")
	ErrInsufficientSpace  = errors.New("không đủ dung lượng đĩa để cập nhật")
	ErrSafetyBackupFailed = errors.New("không tạo được bản sao lưu an toàn trước khi cập nhật")
	ErrHealthCheckFailed  = errors.New("server mới không khởi động hoặc kiểm tra sức khỏe thất bại")
	ErrRollbackFailed     = errors.New("cập nhật thất bại và không thể quay về phiên bản trước")
	ErrNotModified        = errors.New("thông tin phát hành không thay đổi")
	ErrUpdateBusy         = errors.New("đang có thao tác cập nhật khác")
	ErrDeferred           = errors.New("đã hoãn cài đặt bản cập nhật")
)
