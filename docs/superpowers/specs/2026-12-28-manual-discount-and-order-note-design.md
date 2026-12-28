# Giảm giá tay và ghi chú đơn ở màn bán hàng

Ngày 2026-12-28. Trạng thái: đã duyệt.

## 1. Mục đích

Thu ngân ưu đãi riêng cho khách ngay tại quầy (ví dụ bạn của chủ quán tới) mà không phải tạo khuyến mãi, và ghi chú được cho cả đơn.

**Mục tiêu**
- Giảm giá tay cho từng món và chiết khấu tay cả đơn, theo % hoặc số tiền.
- Giảm tay **cộng dồn** lên khuyến mãi tự động.
- Mọi lần giảm truy được ai làm, lúc nào, bao nhiêu.
- Ghi chú cho cả đơn.

**Không làm**
- PIN quản lý, mức trần, phân quyền riêng cho giảm giá.
- Voucher, tích điểm, combo.
- Giảm riêng 1 ly trong một dòng nhiều ly.
- Khách tự nhập giảm giá trên màn gọi món QR.

**Coi là thất bại nếu** tiền thu, tiền hoàn hoặc báo cáo lệch nhau, hoặc hoá đơn đã thu tiền bị đổi số.

Việc này thay đổi mục "manual cashier discounts" trong phần Non-goals của `2026-12-27-promotion-campaigns-design.md` và dòng _Avoid_ của **Promotion** trong `CONTEXT.md`.

## 2. Cách làm

1. **Mở rộng phần khuyến mãi sẵn có (chọn).** Giảm tay là một loại dòng giảm giá nữa, chia xuống từng Charge Allocation như khuyến mãi. Tách bill, gộp bill, huỷ món, comp và hoàn tiền dùng lại logic đang có.
2. Cơ chế riêng cho giảm tay. Phải viết lại toàn bộ logic chỉnh tiền lần thứ hai.
3. Sửa thẳng giá món. Mất giá gốc, không báo cáo được, và ADR-092 đã loại.

Người chủ dự án giao phần kỹ thuật, nên cách 1 là quyết định của người thiết kế.

## 3. Quy tắc giảm giá

### 3.1 Nhập

- Mỗi dòng món có tối đa một giảm tay, mỗi Check có tối đa một chiết khấu tay. Nhập lại là thay thế. Riêng sau khi gộp bill, một Check có thể giữ nhiều dòng (3.5); nhập lại thay thế tất cả.
- Loại: phần trăm (số nguyên 1–100) hoặc số tiền (đồng nguyên, lớn hơn 0).
- Lý do: **bắt buộc**, cắt khoảng trắng, từ 1 đến 200 ký tự; server từ chối nếu thiếu. Bỏ giảm tay không cần lý do.
- Quyền: `sales.operate`.

### 3.2 Thứ tự tính

1. Khuyến mãi món tự động.
2. Giảm tay món, trên phần còn lại của dòng.
3. Khuyến mãi đơn tự động.
4. Chiết khấu tay đơn, trên phần còn lại của đơn.

- % làm tròn lên 1.000đ: theo từng ly với món, một lần với đơn (giống khuyến mãi).
- Số tiền ở món tính trên mỗi ly.
- Không bước nào giảm quá số còn lại.
- Điều kiện tổng bill của khuyến mãi vẫn xét trên giá menu, nên giảm tay không làm mất khuyến mãi.

Ví dụ: 2 trà đào 35.000 = 70.000. Khuyến mãi món 10% là −8.000, còn 62.000. Chủ quán chiết khấu đơn 20% là −13.000 (12.400 làm tròn lên). Phải trả 49.000.

### 3.3 Sửa và khoá

- Sửa hoặc bỏ được trên đơn nháp và trên Check chưa khoá, kể cả món đã gửi bếp.
- Check khoá ở lần thu tiền đầu tiên, như khuyến mãi hiện tại. Sau đó không đổi giảm giá của món đã có và không đổi chiết khấu đơn.
- Món chưa gửi, sẽ vào Check đã khoá, vẫn được giảm tay theo món **trên dòng nháp**. Gửi xong thì cố định.
- Giảm làm Check về 0đ thì Check tự tất toán, khoá và **không mở lại được**. Phải hỏi xác nhận, ghi rõ số tiền giảm và số khách còn phải trả. Server từ chối nếu yêu cầu không kèm cờ xác nhận. Với Check đã có món gửi, hỏi lúc áp; với đơn nháp, hỏi lúc gửi hoặc thanh toán.
- Khi đơn nháp còn món, không được giảm làm Check đang mở về 0đ; phải gửi món trước. Nếu không, Check đóng sớm và phần giảm chưa dùng bị mất.
- Một committed item nằm trên nhiều Check: lệnh giảm món khoá tất cả Check đó và tính lại cùng lúc. Chỉ cần một Check đã khoá là từ chối cả lệnh.

### 3.4 Đơn nháp

- Giảm món lưu theo dòng nháp và đi theo món khi gửi.
- Chiết khấu đơn: nếu đơn nháp sẽ vào một Check đang mở thì sửa thẳng trên Check đó; nếu chưa có Check thì lưu trên đơn nháp và chuyển sang Check khi gửi. Nếu Check đích đã khoá thì từ chối ngay.
- Chỉ đơn nháp có món mới giữ chiết khấu đơn. Bỏ hết món hoặc xoá đơn nháp thì chiết khấu mất theo, nên đơn khách gọi QR không bao giờ nhận nhầm.
- Lúc gửi: Check đích chưa khoá và chưa có chiết khấu tay thì nhận chiết khấu của đơn nháp. Check đã có chiết khấu riêng hoặc đã khoá thì từ chối gửi và yêu cầu bỏ chiết khấu trên đơn nháp.
- Lệnh cho đơn nháp và lệnh cho Check tách riêng. Lệnh cho Check khoá theo thứ tự hiện có (Check, Session, Shift) và cần ca đang mở.
- Ước tính trên màn hình do server tính. Client không tự tính tiền (ADR-053).
- Dòng đang có giảm tay không tự gộp với món cùng loại được thêm sau, và cũng không gộp khi sửa thành giống dòng khác. Bỏ giảm tay mà có dòng giống hệt không giảm thì gộp hai dòng lại.

### 3.5 Tách, gộp, huỷ, hoàn (quyết định của người thiết kế)

Nguyên tắc: **tách và gộp không làm đổi tổng số tiền giảm tay.** Khuyến mãi tự động vẫn tính lại theo quy tắc hiện tại.

- Giảm món đi theo món.
- Tách sang bill mới, chiết khấu đơn theo %: áp cùng % cho cả hai bill.
- Mọi trường hợp tách khác: chia số tiền đang giảm theo giá trị phần chuyển đi và phần ở lại, tính sau khi đã trừ giảm món và khuyến mãi (để không bên nào nhận nhiều hơn số còn phải trả); bill đích cộng phần này vào chiết khấu nó đang có. Sau đó chiết khấu thành số tiền cố định.
- Gộp bill hoặc gộp bàn (chưa khoá): giữ tất cả chiết khấu của các bill nguồn và bill đích, mỗi dòng giữ người làm và lý do. Nếu chỉ một bên có chiết khấu hoặc có từ hai dòng, mỗi dòng thành số tiền bằng mức đang giảm, nên không lan sang món của bill kia.
- Gộp bàn có Check đã khoá: chuyển nguyên các dòng giảm như khuyến mãi hiện tại.
- Huỷ, comp, rút đợt, hoàn tiền: theo quy tắc khuyến mãi hiện tại. Chiết khấu theo số tiền lớn hơn phần còn lại thì dừng ở phần còn lại, và Check 0đ tự tất toán.

## 4. Ghi chú đơn

- Một ghi chú cho cả lượt phục vụ (Service Session), tối đa 200 ký tự, cắt khoảng trắng; để trống là xoá.
- Sửa được tới khi đơn đóng, kể cả sau khi thu tiền.
- Hiện ở màn bán hàng, đơn chờ, màn bếp, phiếu bếp in và lịch sử. Không in trên phiếu tạm tính hay hoá đơn khách.
- Sửa ghi chú không tự in lại phiếu bếp.
- Gộp bàn: nối hai ghi chú; nếu quá 200 ký tự thì cắt phần cuối (quyết định của người thiết kế).
- Ghi chú từng món giữ nguyên như hiện tại.

## 5. Màn hình

```
Trà đào  x2                        70.000
  Khuyến mãi 10%                   -8.000
  Giảm tay                [+ Giảm giá]
─────────────────────────────────────────
Tạm tính                           70.000
Chiết khấu đơn 20%   [sửa] [bỏ]   -13.000
Ghi chú đơn          [+ Thêm]
Phải trả                           49.000
```

- Nút giảm giá ở dòng món và ở phần tổng mở cùng một hộp thoại: chọn % hoặc đ, nhập số và lý do (bắt buộc; chưa có lý do thì không áp được).
- Áp cho cả đơn mang đi và tại bàn, cả món nháp và món đã gửi trên Check chưa khoá.
- Đơn khách gọi QR được gửi ngay khi nhân viên nhận, nên giảm trên Check sau đó.

## 6. Ghi vết, in và báo cáo

- Audit: đặt giảm tay, bỏ giảm tay, sửa ghi chú đơn; kèm người làm, giá trị cũ và mới, lý do. Có nhãn tiếng Việt trong lịch sử.
- Phiếu tạm tính, hoá đơn, hoá đơn khách xem qua QR: dòng "Giảm giá" dưới món, "Chiết khấu đơn" ở phần tổng. Đây là tên cố định; lý do lưu ở cột riêng, không in và không trả về cho màn khách.
- Báo cáo doanh thu, ca, lãi gộp và Excel: giảm tay cộng vào tổng giảm giá, `net = gross − discount − comp` giữ nguyên.
- Báo cáo khuyến mãi và chi tiết ca: thêm phần "Giảm tay" theo nhân viên đã nhập giảm (không phải người thu tiền): số hoá đơn đã hoàn tất có giảm, và số tiền sau khi trừ món đã huỷ.
- Tổng của báo cáo khuyến mãi và mục "không khuyến mãi" trong chi tiết ca chỉ xét nguồn `PROMOTION`; giảm tay hiện ở phần riêng.

## 7. Dữ liệu

- Bảng mới `manual_discounts` giữ ý định: đích là đúng một trong dòng nháp, committed item, đơn nháp hoặc Check; kèm loại, giá trị, lý do, người làm, phiên đăng nhập, thời điểm. Gắn theo committed item để không mất khi tách hoặc gộp.
- `check_discounts` thêm cột nguồn (`PROMOTION` / `MANUAL`); `promotion_id` và `campaign_id` cho phép trống khi `MANUAL`, có ràng buộc kiểm tra. Dòng `MANUAL` chụp lại người làm, lý do và thời điểm nhập; báo cáo và lịch sử đọc từ đây, không đọc từ `manual_discounts`. `check_discount_allocations` và `discount_releases` giữ nguyên.
- Chỉ mục duy nhất của dòng nháp phải tính thêm trạng thái giảm tay, nếu không thêm món cùng loại sẽ lỗi.
- Mọi truy vấn đang inner join `check_discounts` với `promotions` hoặc `promotion_campaigns` phải rà lại để không bỏ sót dòng giảm tay.
- `internal/discount` tính bốn bước ở 3.2; `internal/checkledger` vẫn là nơi duy nhất ghi tiền của Check (ADR-093).
- Ghi chú đơn là một cột trên `service_sessions`.
- Cần một ADR mới ghi quyết định này và cập nhật `CONTEXT.md`.

## 8. Để người làm tự quyết

Tên route và lệnh, hình thức cụ thể của hộp thoại, cách chia migration và thứ tự công việc.
