package winservice

import "errors"

var (
	ErrUnsupportedPlatform = errors.New("chế độ Windows Service chỉ hỗ trợ trên Windows")
	ErrElevationCancelled  = errors.New("người dùng đã hủy yêu cầu quyền Quản trị (UAC)")
	ErrServiceNotInstalled = errors.New("dịch vụ Windows chưa được đăng ký")
	ErrServiceDrift        = errors.New("dịch vụ Windows không khớp với thư mục dữ liệu hiện tại")
	ErrHelperFailed        = errors.New("trình cài đặt dịch vụ gặp lỗi")
)
