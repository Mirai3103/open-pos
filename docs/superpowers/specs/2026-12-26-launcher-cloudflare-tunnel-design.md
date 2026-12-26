# Launcher: truy cập từ Internet qua Cloudflare Tunnel

- **Ngày:** 2026-12-26
- **Tham chiếu:** phần tunnel trong một dự án nội bộ khác của chủ repo (gọi là "bản tham chiếu")
- **Liên quan:** ADR-075 (cách ly guest), ADR-076 (bind LAN), spec L1/L3b

## Mục đích

Khách quét QR gọi món được bằng 4G, không cần Wi-Fi quán. Khi chủ quán muốn, có thể mở thêm cả POS để dùng từ xa. Không cần mở cổng router.

(Mục đích trên là cách tôi hiểu yêu cầu.)

## Mục tiêu

- Bật/tắt Cloudflare Tunnel trong launcher.
- Có token thì dùng tên miền cố định; không có thì dùng địa chỉ tạm `*.trycloudflare.com`.
- Mặc định chỉ mở phần khách. Một công tắc riêng mở thêm phần nhân viên.
- Tunnel lỗi không ảnh hưởng tới bán hàng qua LAN.

## Ngoài phạm vi

- Launcher tự cập nhật chính nó; frp; Bitwarden.
- Tạo tunnel/DNS thay người dùng qua API Cloudflare.
- Tunnel chạy khi launcher đóng. Kể cả ở chế độ Windows Service, bản đầu cần launcher đang mở (thu xuống khay được).
- Tự đổi địa chỉ gốc của QR bàn trong POS. Người dùng dán địa chỉ mới vào ô có sẵn ở màn hình in QR.

## Các cách đã cân nhắc

| Cách | Đánh đổi |
|---|---|
| **A. Cổng lọc trong launcher (chọn)**: cloudflared → cổng lọc `127.0.0.1` → server POS | Một chỗ lọc cho cả tên miền cố định và địa chỉ tạm, đổi công tắc không phải nối lại tunnel. Thêm một reverse proxy nhỏ. |
| B. Lọc bằng ingress `path` trong `cloudflared.yml` | Ít code hơn, nhưng quick tunnel và tunnel cấu hình trên dashboard không theo file này, nên có thể lộ cả POS. |
| C. Lọc trong server POS | Server phải tự phân biệt request LAN và tunnel, dễ sai; hỏng thì lộ POS. |

Hướng tổng thể (mặc định chỉ khách, thêm công tắc nhân viên) do người dùng chốt. Chọn A là quyết định kỹ thuật của tôi.

## Thiết kế

### Cổng lọc

- HTTP server trong launcher, chỉ nghe `127.0.0.1`, cổng cố định trong cấu hình (mặc định `8790`), chuyển tiếp tới `127.0.0.1:<cổng server>`. Cổng cố định để tunnel tạo trên dashboard cũng trỏ vào được. Cổng bị chiếm thì báo lỗi, không tự đổi.
- **Chỉ khách** (mặc định) cho qua: `/guest`, `/guest/*`, `/api/v1/guest/*`, `/media/*`. Còn lại trả 404, gồm cả `/`, `/health` và `/api/v1/guest-orders/*`.
- **Cả nhân viên**: cho qua mọi đường dẫn, trừ `/api/v1/auth/bootstrap` và `/swagger/*` luôn bị chặn.
- So khớp trên đường dẫn đã chuẩn hóa. Đường dẫn có `..`, `\` hoặc dấu `/` mã hóa thì từ chối.
- Bỏ các header `X-Forwarded-*`, `X-Real-IP` và `X-Open-POS-Tunnel` do client gửi, rồi đặt lại: IP lấy từ `CF-Connecting-IP`, proto `https`, `X-Open-POS-Tunnel: 1`. Nhờ vậy giới hạn theo IP của khách không bị giả mạo và cookie phiên có `Secure`.
- Không đặt timeout ngắn hơn long poll của `GET /api/v1/changes`.
- Server POS đang tắt thì trả 503 với câu tiếng Việt ngắn.

### Bảo vệ đăng nhập khi mở phần nhân viên

Hiện `GET /api/v1/auth/identities` không cần đăng nhập và trả về mã đăng nhập của mọi nhân viên. Giới hạn đăng nhập là 5 lần/15 phút **theo mã đăng nhập**. Nếu chỉ mở cổng, người lạ lấy được danh sách mã rồi cố tình nhập sai để khóa nhân viên đang bán tại quán.

Cách xử lý trong server:
- Request có `X-Open-POS-Tunnel` dùng bộ đếm đăng nhập riêng, tách khỏi LAN. Phá từ Internet không khóa được máy trong quán.
- Bộ đếm này chặt hơn: 5 lần/15 phút và 20 lần/ngày cho mỗi mã đăng nhập. Đăng nhập đúng chỉ xóa bộ đếm của kênh đó.
- Request qua tunnel tới `/auth/identities` nhận danh sách rỗng. Màn hình đăng nhập hiện đã gõ mã bằng tay và không dùng danh sách này, nên web không phải sửa.
- Đăng nhập qua tunnel chỉ nhận JSON đọc được mã đăng nhập; dạng khác trả 400. Nếu không, gửi XML sẽ né được bộ đếm theo mã.
- Máy trong LAN giả header này chỉ tự rơi vào bộ đếm chặt hơn và có thêm tối đa 20 lần thử/ngày; chấp nhận được.

PIN 4 số vẫn yếu khi ra Internet. Lúc bật công tắc, hộp xác nhận nói rõ ai có link cũng thấy trang đăng nhập, và khuyên quản lý dùng PIN 8 số.

### cloudflared

- Ghim phiên bản `2026.12.0`, URL và SHA256 như bản tham chiếu. Tải ở lần bật đầu tiên bằng `provision.DownloadWithSHA256`, ghi `.part` rồi đổi tên, có tiến độ. Kiểm lại SHA256 trước mỗi lần chạy.
- Tên miền cố định: giải mã token thành credentials, sinh `cloudflared.yml` với một ingress trỏ vào cổng lọc. Địa chỉ tạm: `tunnel --no-autoupdate --url`.
- Chạy ẩn cửa sổ, trong Job Object đóng cùng launcher. Mỗi lúc chỉ một tiến trình.
- Chuyển sang Go logic nhận dạng log của bản tham chiếu kèm fixture thật đã xóa tên miền, IP và ID. Dòng "origin down" không phải lỗi tunnel.
- Thử lại sau 5 giây, nhân đôi tới 60 giây, ổn định trên 5 phút thì về 5 giây. Token sai thì cloudflared không tự thoát: launcher dừng tiến trình, báo lỗi và chờ người dùng sửa.
- Tunnel chạy theo công tắc, không phụ thuộc server POS đang bật hay tắt. Dừng khi tắt công tắc, đóng launcher, đổi thư mục dữ liệu hoặc gỡ cài đặt.

### Cấu hình và bí mật

- `config.json` thêm mục `tunnel`: `enabled`, `expose_staff`, `hostname`, `gateway_port`. File cũ thiếu mục này thì đọc ra giá trị mặc định (tắt, chỉ khách).
- Token mã hóa bằng DPAPI theo tài khoản Windows, lưu file riêng trong thư mục cấu hình. Không giải mã được (chép sang máy khác) thì yêu cầu nhập lại.
- File credentials chỉ tồn tại khi tunnel chạy; xóa khi dừng và dọn lúc launcher khởi động.
- Token và secret không xuất hiện trong dòng lệnh, log, `config.json`, bản sao lưu hay giao diện sau khi lưu.
- Có token thì bắt buộc có tên miền hợp lệ.

### Giao diện (trang Mạng LAN)

```
Truy cập từ Internet                          [ Bật ]
● Đã kết nối   Cloudflare · tên miền cố định
https://order.quancafe.vn            [Chép] [Mã QR]

Mở cả trang nhân viên (POS)                   [ Tắt ]
Đang tắt: người ngoài chỉ vào được trang gọi món.

Token      ••••••••              [Thay đổi] [Xóa]
Tên miền   order.quancafe.vn
Dịch vụ trên Cloudflare trỏ về http://127.0.0.1:8790
```

- Trạng thái: Tắt, Đang tải, Đang kết nối, Đã kết nối, Lỗi kèm cách sửa.
- Địa chỉ tạm: hiện nhãn "địa chỉ tạm" và câu "Địa chỉ này đổi mỗi lần chạy lại, đừng dùng để in QR dán bàn."
- Chỉ khách: nút QR và chép dùng địa chỉ gốc, dán được vào ô địa chỉ QR bàn. Trang gọi món cần QR riêng của từng bàn.
- Bật công tắc nhân viên cần xác nhận; tắt thì có hiệu lực ngay với request mới, không cần nối lại.

## Kiểm thử

- Cổng lọc: bảng đường dẫn cho cả hai chế độ, gồm `/guest/../api/v1/staff`, `%2e%2e`, `%2f`, `/api/v1/guest-orders`; header giả bị ghi đè; long poll đi qua.
- Server: khóa bộ đếm tunnel không khóa đăng nhập LAN và ngược lại; giới hạn ngày; `identities` rỗng qua tunnel.
- Log, token, thời gian thử lại: chuyển các test và fixture của bản tham chiếu.
- Vòng đời với cloudflared giả: bật/tắt liên tục chỉ còn một tiến trình; token sai thì dừng; file credentials bị xóa.
- Thử tay: địa chỉ tạm bằng 4G, tên miền thật, tunnel tạo từ dashboard, đăng nhập POS từ xa.

## Để người làm quyết định

Cách chia package, tên hàm, bố cục chi tiết của thẻ. Thêm một ADR bổ sung cho ADR-075 và mục hướng dẫn tạo tunnel trong README của bản phát hành.
