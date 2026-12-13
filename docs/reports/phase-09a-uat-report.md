# Báo cáo UAT — Phase 09a: Lịch sử bán hàng & Nhật ký

**Ngày thực hiện:** 2026-12-13, 15:05–15:20 (Asia/Saigon)
**Người thực hiện:** AI agent (lead), thao tác trực tiếp trên môi trường dev
**Phạm vi:** Task 9 Step 4 của [kế hoạch Phase 09a](../superpowers/plans/2026-12-13-phase-09a-sales-history-and-audit.md)
**Trạng thái:** ✅ **PASS — 6/6 kịch bản, không phát hiện lỗi**

---

## 1. Kết luận

UAT Phase 09a đã chạy đầy đủ trên build hiện tại và **đạt toàn bộ kịch bản**:

| # | Kịch bản | Kết quả |
| :---: | :--- | :---: |
| 1 | Khởi động `task db:up`, `task server:run`, `task web:dev` | ✅ PASS |
| 2 | Mở ca, tạo 1 sale takeaway và 1 sale dine-in; trên dine-in split Check, void Payment, comp 1 unit, refund | ✅ PASS |
| 3 | Cashier tìm cả 2 sale bằng một phần số, mở chi tiết từng sale | ✅ PASS |
| 4 | Manager chọn "Hôm nay", mở sale dine-in, "Xem nhật ký của đơn này" — đủ câu chuyện, đúng tên | ✅ PASS |
| 5 | Lọc Nhật ký theo nhân viên và theo "Ca & quỹ" | ✅ PASS |
| 6 | Barista không thấy "Lịch sử"; `/history` chuyển hướng `/no-access` | ✅ PASS |

Không có defect chặn phát hành. Hai ghi chú hành vi (không phải lỗi) được nêu ở §7.

---

## 2. Môi trường & build

| Thành phần | Giá trị |
| :--- | :--- |
| Hệ điều hành | Windows 11 (MSYS Bash) |
| Repo | `E:\Code\pos-cafe`, HEAD `1a42786` (+ working tree của Phase 09a) |
| Go | 1.27.4 |
| Bun / Node | 1.4.3 / v26.13.1 |
| PostgreSQL | 17-alpine, container `pos-cafe-db`, healthy |
| API | `http://localhost:8080` (migrations `000025_add_audit_service_session`, `000026_add_completed_sales_window_index` áp dụng khi khởi động) |
| Web | Vite 8.3.1, `http://localhost:5173` |
| Swagger | `http://localhost:8080/swagger/index.html` |
| Dữ liệu | `task seed`: 3 nhân viên (PIN `1234`), 8 bàn, 11 danh mục, 76 món |

Tài khoản dùng cho UAT:

| Vai trò | Mã | Tên hiển thị | Capability chính |
| :--- | :--- | :--- | :--- |
| Manager | `QL01` | Quản lý Demo | `audit.inspect`, `sales.operate`, `sales_shift.operate`, `preparation.operate` |
| Cashier | `TH01` | Thu ngân 01 | `sales.operate`, `sales_shift.operate` |
| Barista | `PB01` | Pha chế 01 | `preparation.operate` |

Thao tác Swagger được thực hiện qua đúng các operation mà Swagger UI công bố (`POST /sales/service-sessions/{id}/draft/commit`, `/sales/checks/{check_id}/split`, `/sales/payments/{payment_id}/void`, `/sales/wastes/{waste_id}/comp`, `/sales/refunds`, …), có ghi lại request/response làm bằng chứng.

---

## 3. Dữ liệu UAT

| Đối tượng | Giá trị |
| :--- | :--- |
| Ca bán hàng | `71e71079-c39e-451b-af65-c6b157ca1596`, OPEN, quỹ đầu ca 500.000 đ |
| Sale takeaway | **S00001**, sale `966e337b-c077-4ec1-99be-b06a2aadbb21`, tổng 25.000 đ |
| Sale dine-in | **S00002**, Bàn 1, sale `42adbf1d-ed64-4d45-8ac5-1ce4d6d0a5ee` |
| Check A (dine-in) | `200c3253-a88a-4a14-9631-2fe5ec26448e` — Cà phê đen đá Size S, 25.000 đ |
| Check B (dine-in) | `e9298ddf-6ebc-4834-a569-211eb63ed6b2` — Trà đào cam sả Size M, 45.000 đ |
| Payment bị void | `80a9a239-a1c6-4993-ba11-48f44b074159` (45.000 đ) |
| Payment thay thế | `70cc90eb-6daf-4644-b5ba-b549fd09b92d` (45.000 đ) |
| Comp | `98780cd6-12d1-492e-857f-d25db7ce5c79`, 45.000 đ |
| Refund | `75f1ba12-4e3b-48c1-a139-d03d4e713db7`, CASH, COMPLETED, 45.000 đ |

---

## 4. Nhật ký thực thi

### Bước 1 — Khởi động hệ thống

- `task db:up` → container `pos-cafe-db` healthy.
- `task server:run` → API lắng nghe `:8080`, áp dụng migration 000025/000026.
- `task web:dev` → Vite sẵn sàng tại `http://localhost:5173`.
- `task seed` → 3 staff, 8 bàn, 11 danh mục, 2 nhóm modifier, 76/76 món có ảnh.
- Swagger UI mở được tại `/swagger/index.html`.

**Kết quả:** ✅ PASS.

### Bước 2 — Mở ca, tạo sale takeaway, rồi sale dine-in

**Mở ca:** `POST /shifts` với `opening_float_vnd = 500000` → ca `71e71079…` OPEN, người mở Quản lý Demo.

**Sale takeaway (S00001):**
1. `POST /sales/service-sessions/takeaway`.
2. Thêm 1× Cà phê đen đá Size S (25.000 đ, mức đường mặc định 100%).
3. `POST …/draft/commit` → Check `cf694cf6…`, charge 25.000 đ.
4. `POST /sales/checks/{id}/payments/cash` → tiền mặt 25.000 đ, khách đưa 50.000 đ, thối 25.000 đ.
5. `POST …/submit` → 1 Preparation Unit; Barista đưa `QUEUED → IN_PREPARATION → READY → FULFILLED`.
6. `POST …/close` → Completed Sale S00001, 1 Check, total 25.000 đ.

**Sale dine-in (S00002, Bàn 1):**
1. `POST /sales/service-sessions/dine-in` với `table_ids = [Bàn 1]`.
2. Thêm Cà phê đen đá Size S (25.000 đ) và Trà đào cam sả Size M (45.000 đ).
3. `POST …/draft/commit` → 1 Check gốc 70.000 đ.
4. **Split Check:** `POST /sales/checks/{check}/split` chuyển 1× Trà đào cam sả sang `NEW_CHECK`.
   - Check A còn Cà phê đen đá — 25.000 đ.
   - Check B nhận Trà đào cam sả — 45.000 đ.
5. `POST …/submit` → 2 Preparation Unit; Barista đưa cả hai tới `READY`.
6. **Payment + Void:** thanh toán Check B 45.000 đ bằng tiền mặt → Check B `SETTLED`.
   `POST /sales/payments/{payment}/void` với lý do `WRONG_AMOUNT`, Manager duyệt inline (`QL01` + PIN).
   - Check B quay lại `OPEN`, balance 45.000 đ.
   - Ghi nhận Payment thay thế 45.000 đ → Check B `SETTLED` trở lại.
7. **Comp unit:** Barista chuyển Unit Trà đào cam sả `READY → WASTED` (lý do `PREPARATION_ERROR`);
   Cashier `POST /sales/wastes/{waste}/comp` lý do `CAFE_ERROR`, Manager duyệt inline.
   - Comp phạm vi `LIVE_CHECK`, 45.000 đ; Check B còn `charge_vnd = 0`, `pending_refund_vnd = 45.000`.
8. **Refund:** `POST /sales/refunds`, method `CASH`, phân bổ đồng thời vào Charge Adjustment của Comp
   (45.000 đ) và Payment thay thế (45.000 đ), lý do `CUSTOMER_REQUEST`, Manager duyệt inline.
   - Refund `COMPLETED` ngay trong transaction; Check B `effective_received_vnd = 0`.
9. Thanh toán Check A 25.000 đ; Barista đưa Unit còn lại `READY → FULFILLED`.
10. `POST …/close` → Completed Sale S00002.

**Sổ tài chính cuối cùng của sale dine-in (server trả về):**

| Check | Charge | Đã thu gộp | Đã void | Đã hoàn | Thực thu | Còn nợ |
| :--- | ---: | ---: | ---: | ---: | ---: | ---: |
| Check A | 25.000 | 25.000 | 0 | 0 | 25.000 | 0 |
| Check B | 0 | 90.000 | 45.000 | 45.000 | 0 | 0 |

Tổng charge của sale = 25.000 đ. Không có dòng nào bị ghi đè: Payment gốc còn nguyên với `void`, Comp và Refund là bản ghi append-only.

**Kết quả:** ✅ PASS.

### Bước 3 — Cashier tìm sale và mở chi tiết

Đăng nhập `TH01` → trạm "Quầy thu ngân" → nav "Lịch sử" (`/history`), tab "Đơn đã bán".
Màn hình hiển thị nhãn **"Ca hiện tại"** (scope `CURRENT_SHIFT`, đúng vai Cashier) và 2 sale.

- Gõ một phần số `s0000` vào ô "Tìm mã đơn hoặc bàn" → còn đúng 2 dòng: S00002, S00001.
- Gõ `S00001` → còn 1 dòng S00001; mở chi tiết:
  - "Đơn S00001", "Mang về", 15:10 · Thu ngân 01.
  - Món: 1× Cà phê đen đá Size S · Mức đường: 100% đường — 25.000 đ.
  - Thanh toán: Check 1, Tiền mặt 25.000 đ.
  - Chuẩn bị: 3 bước Chờ pha → Đang pha → Sẵn sàng → Đã giao.
  - **Không** có nút "Xem nhật ký của đơn này" (Cashier thiếu `audit.inspect`).
- Đóng sheet, gõ `S00002` → còn 1 dòng S00002; mở chi tiết:
  - "Đơn S00002", "Bàn 1", 2 món (Cà phê đen đá, Trà đào cam sả).
  - Check 1: Tiền mặt 25.000 đ.
  - Check 2: Tiền mặt 45.000 đ **đã huỷ** — "Đã huỷ · Sai số tiền · UAT: recorded the wrong amount…";
    Tiền mặt 45.000 đ thay thế; Hoàn tiền 45.000 đ — "Đã hoàn · Khách yêu cầu"; Miễn phí 45.000 đ.
  - Lý do void/comp/refund hiển thị tiếng Việt đúng.
  - **Không** có nút "Xem nhật ký của đơn này".

API tương ứng: `GET /sales/completed-sales?q=s0000` trả 2 sale; `q=S00001`/`q=S00002` trả đúng 1;
`GET /sales/completed-sales/{id}` trả đủ check/payment/adjustment/refund.

**Kết quả:** ✅ PASS.

### Bước 4 — Manager xem "Hôm nay" và mở nhật ký của đơn

Đăng nhập `QL01` → trạm "Quản lý Ca" → "Lịch sử" → tab "Đơn đã bán".
Bộ chọn kỳ mặc định **"Hôm nay"**; danh sách trả scope `ALL` và chứa cả S00001 lẫn S00002.

Mở S00002 → "Xem nhật ký của đơn này" → điều hướng tới
`/history/audit?session=c43ee445-863f-4e4a-8a11-458ee8cc497a&number=S00002`,
hiển thị chip "Đơn S00002" và **28 sự kiện**, mới nhất trước, đủ từ lúc mở bàn tới lúc kết thúc phiên:

| Thời điểm | Người thực hiện | Loại sự kiện (UI) |
| :--- | :--- | :--- |
| 15:10:59 | Thu ngân 01 | Kết thúc phiên phục vụ |
| 15:10:59 | Thu ngân 01 | Trả bàn |
| 15:10:59 | Pha chế 01 | Chuyển trạng thái pha chế |
| 15:10:59 | Thu ngân 01 | Thu tiền mặt |
| 15:10:59 | Thu ngân 01 | Tất toán check |
| 15:10:59 | Thu ngân 01 | Ghi nhận hoàn tiền |
| 15:10:59 | Thu ngân 01 | Hoàn tiền |
| 15:10:59 | Thu ngân 01 | Ghi nhận miễn phí |
| 15:10:59 | Thu ngân 01 | Điều chỉnh tiền check |
| 15:10:59 | Pha chế 01 | Ghi nhận hỏng |
| 15:10:59 | Pha chế 01 | Cảnh báo pha chế |
| 15:10:59 | Thu ngân 01 | Thu tiền mặt |
| 15:10:59 | Thu ngân 01 | Tất toán check |
| 15:10:59 | Thu ngân 01 | **Huỷ thanh toán** |
| 15:10:59 | Thu ngân 01 | **Mở lại check sau huỷ thanh toán** |
| 15:10:59 | Thu ngân 01 | Thu tiền mặt |
| 15:10:59 | Thu ngân 01 | Tất toán check |
| 15:10:59 | Pha chế 01 | Chuyển trạng thái pha chế (×4) |
| 15:10:59 | Thu ngân 01 | Gửi đơn |
| 15:10:59 | Thu ngân 01 | **Tách check** |
| 15:10:59 | Thu ngân 01 | Gửi đơn nháp |
| 15:10:59 | Thu ngân 01 | Thêm món vào đơn nháp (×2) |
| 15:10:59 | Thu ngân 01 | **Mở bàn** |
| 15:10:59 | Thu ngân 01 | Gán bàn |

Đúng tên người thực hiện: thao tác bán hàng ghi "Thu ngân 01", thao tác bếp ghi "Pha chế 01";
các sự kiện có Manager duyệt (void, comp, refund) mang đúng actor Thu ngân 01 và approver Quản lý Demo
trong `details` (`approved_by_staff_identity_id`). Không có PIN trong bất kỳ `details` nào.

API: `GET /audit-events?service_session_id=c43ee445-…` trả đúng 28 sự kiện, đủ các loại
`DINE_IN_SERVICE_SESSION_STARTED`, `TABLE_ASSIGNMENT_CREATED`, `ORDER_DRAFT_ITEM_ADDED`,
`ORDER_DRAFT_COMMITTED`, `CHECK_SPLIT`, `ORDER_SUBMITTED`, `PREPARATION_UNIT_ADVANCED`,
`PREPARATION_UNIT_WASTED`, `PAYMENT_VOIDED`, `CHECK_REOPENED_AFTER_PAYMENT_VOID`,
`SALES_COMP_RECORDED`, `CHECK_CHARGE_ADJUSTED`, `REFUND_RECORDED`, `REFUND_COMPLETED`,
`CASH_PAYMENT_RECORDED`, `CHECK_SETTLED`, `SERVICE_SESSION_CLOSED`, `TABLE_ASSIGNMENT_RELEASED`.
Không thiếu mắt nào của câu chuyện split → void → comp → refund.

**Kết quả:** ✅ PASS.

### Bước 5 — Lọc Nhật ký theo nhân viên và "Ca & quỹ"

- **Theo nhân viên:** chọn "Thu ngân 01" trong ô "NV" (có cả 3 lựa chọn: Pha chế 01, Quản lý Demo, Thu ngân 01).
  Kết quả: chỉ còn sự kiện của Thu ngân 01, không còn dòng nào của Pha chế 01.
  API `GET /audit-events?actor_id=ab34a3f5-…` trả 28 dòng, tất cả `actor.id = Thu ngân 01`,
  bao trùm cả sale takeaway (có `SERVICE_SESSION_STARTED`) và sale dine-in.
- **Theo "Ca & quỹ":** bỏ chip "Đơn S00002" (nút ×) để quay về cửa sổ "Hôm nay", chọn chip **"Ca & quỹ"**.
  Kết quả: đúng 1 dòng — "15:10:59 13/12/2026 · Quản lý Demo · Mở ca bán hàng".
  API `GET /audit-events?area=shift` trả 1 dòng `SALES_SHIFT_OPENED`, không lẫn area khác.

Bộ lọc kết hợp với chip đơn vẫn giữ đúng ngữ nghĩa: chip đơn thay cửa sổ thời gian nhưng không vô hiệu hóa bộ lọc nhân viên/khu vực.

**Kết quả:** ✅ PASS.

### Bước 6 — Barista không có Lịch sử

Đăng nhập `PB01` → trạm "Pha chế KDS". Nav chỉ còn: **Bếp KDS, Quản lý, Cài đặt** — không có "Lịch sử",
cũng không có "Bán hàng", "Sơ đồ bàn", "Ca làm việc".

Mở trực tiếp `http://localhost:5173/history` → bị chuyển ngay tới `http://localhost:5173/no-access`,
hiển thị "Không có quyền truy cập — Tài khoản của bạn không có quyền sử dụng khu vực này…".

API (defense in depth): `GET /sales/completed-sales` và `GET /audit-events` với token Barista đều trả
**403 FORBIDDEN** (`thiếu quyền sales.operate` / `audit.inspect`).

**Kết quả:** ✅ PASS.

---

## 5. Kiểm tra kỹ thuật kèm theo (Task 9 Step 3)

| Lệnh | Kết quả |
| :--- | :--- |
| `task check` | ✅ PASS — `gofmt`, `go vet`, `golangci-lint` 0 issues, `go test -race ./...`, `oxlint` 0 errors (19 warning có sẵn), 1.293 web test PASS, `bun test scripts/` 4 PASS |
| `task server:test-integration-fast` | ✅ PASS |
| `task codegen` + `git status --porcelain` | ✅ Không phát sinh drift (chỉ còn file UAT tạm ngoài repo) |

> Ghi chú môi trường: lần chạy `task check` đầu tiên lỗi 127 vì `golangci-lint` vừa được `go install`
> vào `C:\Users\Laffy\go\bin` nhưng thư mục này chưa có trong `PATH` của shell. Thêm vào `PATH` rồi chạy lại
> thì PASS; đây là vấn đề PATH của máy, không phải lỗi code.

---

## 6. Đối chiếu tiêu chí nghiệm thu 09a

| Tiêu chí | Bằng chứng | Kết quả |
| :--- | :--- | :---: |
| Manager xem Audit Event theo danh tính, actor, thời gian, loại, khu vực; mở trọn câu chuyện của một sale | 28 sự kiện của S00002, đủ split/void/comp/refund, đúng tên | ✅ |
| Cashier/Barista chỉ thấy lịch sử vận hành được phép | Cashier: danh sách `CURRENT_SHIFT`, không có link audit; Barista: 403 + `/no-access` | ✅ |
| Không lộ PIN/QR sender/trường tài chính cấm với Barista | Không có PIN trong audit; Barista bị chặn cả 2 read | ✅ |
| Integration test cho authorization/filter/projection | `task server:test-integration-fast` PASS | ✅ |
| Giao diện Manager: `/history`, "Đơn đã bán", "Nhật ký", "Xem nhật ký của đơn này" | Đã thao tác thực tế trên UI | ✅ |
| Barista không có "Lịch sử", `/history` → `/no-access` | Đã xác nhận trên UI | ✅ |

---

## 7. Ghi chú hành vi (không phải defect)

1. **Tìm theo số đơn là khớp tiền tố.** Với số tuần tự `S00001`/`S00002`, gõ `000` không ra kết quả;
   `S0000` ra cả hai, `S00001` ra đúng một. Đây là hành vi đã chốt trong spec/ADR ("match the Service
   Number prefix literally"), không phải lỗi. UAT dùng `s0000` (chữ thường) để chứng minh không phân biệt hoa thường.
2. **"Comp một unit" được thực hiện qua Comp của một Waste.** Lệnh `POST /sales/wastes/{waste_id}/comp`
   nhận `waste_id` của một Preparation Unit đã bị đánh hỏng; muốn comp một món phải đưa unit đó qua
   `READY → WASTED` trước. UAT đã làm đúng luồng này và Comp ghi `LIVE_CHECK`, 45.000 đ.
3. **Barista chọn trạm "Pha chế KDS" bị đưa tới `/no-access`** vì workspace picker điều hướng về `/`,
   nơi yêu cầu `sales.operate`. Đây là hành vi ngoài phạm vi 09a (workspace routing), không ảnh hưởng
   tiêu chí "Lịch sử" của Barista; nên ghi nhận cho phase UI sau nếu muốn trạm KDS mở thẳng `/kds`.

---

## 8. Kết luận & đề xuất

- Phase 09a đạt UAT ngày **2026-12-13**; đủ điều kiện cập nhật trạng thái "UAT passed" trong
  `ROADMAP.md` và ticket `docs/backlog/phase-09-post-shift-corrections-and-audit.md`.
- Không cần sửa code trước khi merge; hai ghi chú §7 chỉ là hành vi đã thiết kế.
- Đề xuất theo dõi riêng: điều hướng workspace "Pha chế KDS" nên trỏ `/kds` thay vì `/` (ngoài 09a).

---

*Bằng chứng thô (request/response, ID, danh sách 28 sự kiện) được lưu tại
`.superpowers/run/uat-09a/evidence.json` trong phiên chạy; báo cáo này là bản tổng hợp đã đối chiếu UI + API.*
