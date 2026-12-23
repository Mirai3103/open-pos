# Impeccable Audit — Web POS nhân viên (The MAY Coffee)

- **Ngày:** 2026-12-23
- **Repo / nhánh:** `/home/ubuntu/projects/open-pos` · `audit/impeccable-web-ui`
- **Phạm vi:** chỉ `apps/web` (web nhân viên: TanStack Start/React 19/Vite/Tailwind v4, tiếng Việt). Không bao gồm `apps/guest`.
- **Impeccable:** v4.13.20 (`pbakaus/impeccable`), playbook `reference/audit.md` (5 dimension, P0–P3, Implementation Integrity verdict).
- **Phương pháp:**
  - **Detector source (bắt buộc, đã chạy):** `impeccable detect --json src index.html` trong `apps/web` (và `--no-config`) → quét 938 file `.css/.ts/.tsx`; **0 finding** (regex pass; các rule cần render như tiny-text/low-contrast không chạy trên source — đây là undercount, không phải "sạch tuyệt đối").
  - **Detector URL live:** chạy trực tiếp `detect https://pos.huuhoang.tech/auth/login` thất bại do Chromium sandbox của máy (`Running as root without --no-sandbox`). Đã chạy được bằng `detect --cdp 9222` (Chromium của Playwright, `--no-sandbox`, viewport 1280×800 và 390×844) → **1 advisory duy nhất: `cream-palette`** trên `body` (`rgb(247, 242, 234)`).
  - **Rendered checks:** Playwright (Chromium) trên `https://pos.huuhoang.tech/auth/login` tại 1280×800, 1280×720, 390×844, dark mode, 200% cỡ chữ, đo focus ring/computed style, network/font payload. Các màn sau đăng nhập **không được render live** để tránh can thiệp bot farm đang chạy trên prod; các màn đó được audit bằng source + detector.
  - **Không sửa code sản phẩm.** Chỉ tạo file báo cáo này.

---

## Audit Health Score

| # | Dimension | Score | Key Finding |
|---|-----------|-------|-------------|
| 1 | Accessibility | **2** | 26 overlay tự dựng (8 overlay không có `role="dialog"`), không có focus trap/restore; focus ring 20–30% alpha đo được ~1.4–1.7:1; 6 nút đóng icon-only không có accessible name; workspace picker không truyền trạng thái chọn. |
| 2 | Performance | **3** | Code-splitting, lazy-load ảnh, React Compiler, FCP ~490 ms; nhưng 12 file woff2 ≈ 219 KB (~43% payload login 508 KB), clock 1 Hz re-render cả header, reduced-motion mới phủ 4 class. |
| 3 | Theming | **3** | Hệ token đầy đủ, dark mode hoạt động (đã render kiểm chứng), có test chặn raw palette + contrast token; còn hard-code hex trong canvas/print QR. |
| 4 | Responsive Design | **2** | Đa số màn có breakpoint; nhưng CTA chính "Vào ca làm việc" nằm dưới fold ở 1280×720/800 (đo được) và POS có min-width cứng 320 + 320 px nên bị cắt dưới ~660 px. |
| 5 | Implementation Integrity | **2** | Token/brand nhất quán và có test, nhưng tầng tương tác bỏ qua primitive của chính hệ thống (26 overlay tự dựng vs 1 chỗ dùng `Dialog`), còn nội dung bịa/khó hiểu ("Chi nhánh Tây Hồ", "Khu vực chính"), component mock chết và chuỗi tiếng Anh sót lại. |
| **Total** | | **12/20** | **Acceptable (significant work needed)** |

**Rating bands:** 18–20 Excellent · 14–17 Good · 10–13 Acceptable · 6–9 Poor · 0–5 Critical.

**Tổng findings:** 19 (P0: 0 · P1: 4 · P2: 10 · P3: 5).

---

## Implementation Integrity Verdict

**FAIL (có điều kiện) — hệ token nhất quán, nhưng tầng overlay và nội dung tĩnh vi phạm tính toàn vẹn.**

Bằng chứng đã xác minh:

- **Đạt:** bảng màu/espresso-cream là brand thật, có `docs/design-system/pos-cafe/DESIGN.md` và test chặn palette thô (`apps/web/src/lib/no-raw-palette.test.ts`) + test contrast token (`apps/web/src/lib/theme-contrast.test.ts`); không có class palette Tailwind thô trong `src`; dark mode render đúng (`html.dark`); copy tiếng Việt đặc thù POS (ca, bàn, pha chế, VietQR).
- **Không đạt:** 26 overlay tự dựng `fixed inset-0` thay vì dùng `components/ui/dialog.tsx` (chỉ `change-server-dialog.tsx:3` dùng `Dialog`); 8 overlay không có `role="dialog"`/`aria-modal`; không có bất kỳ focus trap / `inert` nào trong `src`; 6 nút đóng icon-only không có accessible name; tồn tại dữ liệu bịa/không có nguồn (`Chi nhánh Tây Hồ`, `Khu vực chính` cho mọi bàn), component mock chết với doanh thu giả, và chuỗi tiếng Anh sót lại trong primitive dùng chung.
- **Detector:** source 0 finding; live URL 1 advisory `cream-palette`. Advisory này là **false positive theo brief đã ghim**: "cream and roast" là chủ đích thương hiệu (`docs/design-system/pos-cafe/DESIGN.md:186`, `apps/web/src/index.css:87`), nên không tính là lỗi.

---

## Executive Summary

- **Audit Health Score: 12/20 — Acceptable (significant work needed).**
- **Tổng issues:** 19 — P0: 0 · P1: 4 · P2: 10 · P3: 5.
- **5 vấn đề nổi bật nhất:**
  1. **P1** — 26 overlay tự dựng; 8 overlay không có role dialog; không overlay nào trap/restore focus hoặc vô hiệu hoá nền (`inert`) → người dùng bàn phím/trình đọc màn hình đi lạc ra sau modal (đặc biệt các dialog tiền: mở ca, di chuyển tiền, kết ca, đối soát).
  2. **P1** — Focus ring 20–30% alpha (đo 1.41:1 trên nền card) hoặc bị xoá hẳn (`focus:outline-none` không thay thế) ở PIN pad, input đăng nhập, ô tìm món, card bàn, workspace picker.
  3. **P1** — 6 nút đóng chỉ có icon `<X>` không có `aria-label`/tên (28×28 px) trong các dialog ca/quản lý duyệt.
  4. **P1** — Workspace picker không truyền trạng thái chọn (`aria-pressed`/radio) và bỏ focus outline → không biết đang chọn trạm nào, không thấy focus khi Tab.
  5. **P2** — CTA chính "Vào ca làm việc" nằm ngoài màn hình ở 1280×720 và 1280×800 (đo: card cao 788 px, nút top 803) phải cuộn trong container mới thấy; POS có min-width cứng 320 + 320 px.
- **Recommended next steps:** sửa tầng modal/focus trước (P1), sau đó bổ sung nhãn/ARIA cho form & selection, xử lý fold của login/POS, giảm font payload; cuối cùng `/impeccable polish`.

---

## Detailed Findings by Severity

### P0 — Blocking

Không có.

### P1 — Major

#### [P1] Tầng modal tự dựng thiếu dialog semantics, focus trap và focus restore

- **Location:**
  - 8 overlay không có `role="dialog"`/`aria-modal`: `apps/web/src/features/shift/components/open-shift-dialog.tsx:60`, `open-shift-dashboard.tsx:159`, `cash-count-dialog.tsx:60`, `cash-movement-dialog.tsx:111`, `close-shift-dialog.tsx:175`, `qr-observation-dialog.tsx:66`, `apps/web/src/components/feedback/manager-approval-dialog.tsx:92`, `apps/web/src/features/auth/components/lock-overlay.tsx:61`.
  - 18 overlay khai báo `role="dialog"` `aria-modal="true"` nhưng không trap focus/restore/`inert`: `confirm-action-dialog.tsx:32`, `item-picker-dialog.tsx:301`, `payment-dialog.tsx:166`, `completed-sale-dialog.tsx:47`, `withdraw-round-dialog.tsx:49`, `change-tables-dialog.tsx:93`, `merge-session-dialog.tsx:54`, `restore-availability-dialog.tsx:21`, `waste-dialog.tsx:74`, `correct-state-dialog.tsx:105`, `retire-dialog.tsx:26`, `form-bits.tsx:57`, `toggle-enabled-dialog.tsx:19`, `open-table-dialog.tsx:58`, `table-name-dialog.tsx:54`, `session-picker.tsx:18`, `table-qr-dialog.tsx:206/432`, `batch-qr-print-dialog.tsx:126`.
  - Chỉ `apps/web/src/features/desktop/components/change-server-dialog.tsx:3` dùng primitive `Dialog`; không có `focus-trap`/`inert` nào trong `src` (grep 0 kết quả). Lock overlay không có role, nền vẫn tab tới được.
- **Category:** Accessibility / Implementation Integrity
- **Impact:** Người dùng bàn phím Tab ra sau lớp phủ và kích hoạt nút ẩn; trình đọc màn hình không biết đang ở modal (các dialog tiền như Mở ca/Kết ca/Đối soát đặc biệt rủi ro). Khi đóng dialog focus không trở lại nút mở.
- **WCAG/Standard:** WCAG 2.4.3 Focus Order, 4.1.2 Name/Role/Value, 2.1.2 No Keyboard Trap (gián tiếp); WAI-ARIA Dialog (Modal) Pattern.
- **Recommendation:** Dùng `Dialog`/`Sheet` của Base UI đã có sẵn (tự trap focus, Escape, `aria-modal`, restore focus, `inert` nền), hoặc tối thiểu bọc overlay trong một `Modal` chung; thêm `role="dialog" aria-modal="true" aria-labelledby` cho 8 overlay còn thiếu.
- **Suggested command:** `/impeccable polish` (kèm `/impeccable harden` cho luồng ca/đối soát).

#### [P1] Focus ring dưới 3:1 hoặc bị xoá không thay thế

- **Location:**
  - `focus:ring-*/20` hoặc `/30` (17 chỗ theo grep `focus:ring-[a-z-]+/(10|20|30)`): `features/auth/components/pin-pad.tsx:89,102,115,125`, `features/auth/components/login-view.tsx:107`, `features/pos/components/menu-grid.tsx:81`, `features/pos/components/item-picker-dialog.tsx:221`, `features/tables/components/table-card.tsx:245`; thêm `/30`: `components/layout/pos-header.tsx:162,191`, `features/auth/components/auth-header.tsx:63-66`, `features/tables/components/table-card.tsx:210`, `features/catalog/components/item-form-panel.tsx:248`, `form-bits.tsx:8`, `retire-dialog.tsx:55`, `staff-form-modal.tsx:23`, `availability-board.tsx:88`.
  - `focus:outline-none` không có ring thay thế: `features/tables/components/table-card.tsx:66,105,171`, `features/auth/components/workspace-picker.tsx:107`.
- **Category:** Accessibility
- **Impact:** Người dùng bàn phím không thấy đang focus ở đâu (đã render kiểm chứng: nút "Số 1" có box-shadow `oklab(0.404 0.053 0.060 / 0.2) 0 0 0 2px`; tính theo token = **1.41:1** trên card `#fffdf9`, 1.7:1 ở /30; ngưỡng cần ≥ 3:1). Trên card bàn/workspace picker focus gần như vô hình.
- **WCAG/Standard:** WCAG 2.4.7 Focus Visible; 2.4.11 Focus Appearance (AAA, 3:1); 1.4.11 Non-text Contrast.
- **Recommendation:** Dùng `focus-visible:ring-2 focus-visible:ring-ring` (ring token đặc, alpha 100%) hoặc `outline: 2px solid var(--ring)` + `outline-offset: 2px`; bỏ hẳn pattern ring/20 và không `focus:outline-none` khi chưa có thay thế.
- **Suggested command:** `/impeccable polish`

#### [P1] Nút đóng icon-only không có accessible name

- **Location:** `components/feedback/manager-approval-dialog.tsx:110`, `features/shift/components/cash-count-dialog.tsx:72`, `features/shift/components/cash-movement-dialog.tsx:123`, `features/shift/components/close-shift-dialog.tsx:187`, `features/shift/components/qr-observation-dialog.tsx:78`, `features/shift/components/open-shift-dialog.tsx:72`.
- **Category:** Accessibility
- **Impact:** Trình đọc màn hình đọc "button" không tên; 6 nút này là lối thoát duy nhất của các dialog tiền (kích thước chỉ ~28×28 px do `p-1` + icon 20 px). Chuẩn khác: `restore-availability-dialog.tsx:38` có `aria-label="Đóng"` để tham chiếu.
- **WCAG/Standard:** WCAG 4.1.2 Name, Role, Value; 2.5.8 Target Size (Minimum) đạt 24 px nhưng dưới khuyến nghị 44 px.
- **Recommendation:** Thêm `aria-label="Đóng"` (và tăng vùng bấm lên `h-12 w-12`/`min-h-[48px]`) cho cả 6 nút; hoặc chuyển các dialog này sang primitive `Dialog`.
- **Suggested command:** `/impeccable polish`

#### [P1] Workspace picker không truyền trạng thái chọn và bỏ focus

- **Location:** `features/auth/components/workspace-picker.tsx:98-120` (các `<button>` chọn trạm), `:107` (`focus:outline-none`, không `aria-pressed`/`role="radio"`/`aria-checked`).
- **Category:** Accessibility
- **Impact:** Người dùng trình đọc màn hình nghe 3 nút "Quầy thu ngân / Pha chế KDS / Quản lý Ca" mà không biết trạm nào đang chọn; người dùng bàn phím không thấy focus. Đây là bước bắt buộc trước khi vào làm việc.
- **WCAG/Standard:** WCAG 4.1.2 Name, Role, Value; 2.4.7 Focus Visible; 3.3.2 Labels or Instructions.
- **Recommendation:** Dùng `role="radiogroup"` + `role="radio"` `aria-checked`, hoặc `aria-pressed={isSelected}`; thêm focus ring đặc; cân nhắc dùng `ToggleGroup`.
- **Suggested command:** `/impeccable polish`

### P2 — Minor

#### [P2] Lạm dụng `role="tablist"/"tab"` cho điều hướng route và bộ lọc không có tabpanel/arrow-key

- **Location:** `features/history/components/history-layout.tsx:25` (`nav role="tablist"`) + `:32` (`<a role="tab">`); `features/manage/components/manage-layout.tsx:38,45`; `features/catalog/components/catalog-nav.tsx:59,66`; `features/pos/components/payment-dialog.tsx:224,232`; `features/manage/components/availability-board.tsx:29,117`.
- **Category:** Accessibility
- **Impact:** Trình đọc màn hình hướng dẫn dùng mũi tên trái/phải và mong đợi `tabpanel`; thực tế là link điều hướng/segment button không có roving tabindex hay arrow-key, không có `aria-controls`/tabpanel. Mẫu bàn phím bị sai kỳ vọng.
- **WCAG/Standard:** WCAG 4.1.2; WAI-ARIA Tabs Pattern (authoring practices).
- **Recommendation:** Với điều hướng route: bỏ `role="tab"`, dùng `<nav aria-label>` + `aria-current="page"`. Với bộ lọc/phương thức thanh toán: dùng `aria-pressed` hoặc triển khai đúng Tabs pattern (roving tabindex, ArrowLeft/Right, `tabpanel`).
- **Suggested command:** `/impeccable polish`

#### [P2] Form control thiếu nhãn liên kết chương trình

- **Location:** `features/pos/components/menu-grid.tsx:72-85` (search chỉ có `placeholder`, không `aria-label`/`label`); `features/pos/components/item-picker-dialog.tsx:209-225` ("Ghi chú pha chế" là `<span>`, input không id/aria-label); `features/shift/components/open-shift-dialog.tsx:96-101` (`<label>` không `htmlFor`, `<Input>` không id/aria-label); `components/feedback/manager-approval-dialog.tsx:115-130` (2 `<label>` không gắn với control; PIN display là `<label>` không có control).
- **Category:** Accessibility
- **Impact:** Placeholder biến mất khi gõ; trình đọc màn hình đọc tên control bằng placeholder ("VD: MGR01", "Ví dụ: Ít ngọt...") thay vì nhãn thật; người dùng di chuyển focus không nghe được mục đích trường.
- **WCAG/Standard:** WCAG 1.3.1 Info and Relationships; 3.3.2 Labels or Instructions; 4.1.2.
- **Recommendation:** Dùng `<label htmlFor>` + `id` (hoặc `aria-label`) cho các input trên; đổi "Ghi chú pha chế"/"Mã PIN Quản lý" thành label thật; thêm `aria-label` cho ô tìm món.
- **Suggested command:** `/impeccable polish`

#### [P2] Trạng thái/lỗi PIN đăng nhập và màn khoá không được thông báo

- **Location:** `features/auth/components/login-view.tsx:151-164` (khối "Feedback & Status Message" là `<div>` thường, lỗi `messageForError` là `<span>`); `features/auth/components/lock-overlay.tsx:118-130`; chuỗi đếm PIN (`pin.length`) không có text cho trình đọc màn hình; toàn repo không có `aria-live` (grep 0).
- **Category:** Accessibility
- **Impact:** Khi nhập sai PIN (rung + đổi màu), người dùng khiếm thị không biết lỗi gì, đã nhập mấy số, hay đang xác thực.
- **WCAG/Standard:** WCAG 4.1.3 Status Messages; 3.3.1 Error Identification.
- **Recommendation:** Thêm `role="alert"` cho lỗi, `role="status" aria-live="polite"` cho trạng thái đang xác thực/số ký tự; thêm `aria-label`/text ẩn cho nhóm PIN slots.
- **Suggested command:** `/impeccable polish`

#### [P2] Touch target < 44 px trong ứng dụng cảm ứng POS

- **Location:** nút đóng 28 px (6 file ở P1-3); `features/shift/components/open-shift-dialog.tsx:84` (`h-8`), `features/shift/components/closing-reconciliation-view.tsx:132,135`, `features/shift/components/close-shift-dialog.tsx:251` (`h-9`), `features/history/components/audit-row.tsx:31` (`h-8 w-8`); `features/pos/components/draft-item-row.tsx:101,124,139` (40 px), `features/pos/components/menu-grid.tsx:91` (40 px), `features/tables/components/table-card.tsx:245` (48 px nhưng menu trigger 48 ok); `components/layout/pos-header.tsx:101` tab desktop cao 40 px.
- **Category:** Accessibility / Responsive
- **Impact:** Thao tác thu ngân bằng ngón tay dễ bấm nhầm, nhất là nút xoá/xóa món và nút đóng dialog tiền. Vẫn đạt ngưỡng tối thiểu 24 px của WCAG 2.5.8 nên không phải lỗi AA, nhưng dưới khuyến nghị 44 px.
- **WCAG/Standard:** WCAG 2.5.8 AA (đạt), khuyến nghị 44×44 px (WCAG 2.5.5 AAA).
- **Recommendation:** Nâng vùng bấm các nút thao tác tần suất cao lên `min-h-[44px] min-w-[44px]` (có thể giữ icon nhỏ nhưng tăng padding/pseudo hit area).
- **Suggested command:** `/impeccable adapt`

#### [P2] CTA đăng nhập "Vào ca làm việc" nằm dưới fold ở màn 720/800 px cao

- **Location:** `features/auth/components/login-view.tsx:69-181` (card `p-6 sm:p-8`, logo `size-28`, keypad 4 hàng × 56/64 px); khung cuộn trong `routes/__root.tsx:54,57` (`h-dvh overflow-hidden` + `min-h-0 flex-1 overflow-auto`); nút submit tại `login-view.tsx:172-179`.
- **Category:** Responsive
- **Impact:** Đo live trên `https://pos.huuhoang.tech/auth/login`: tại 1280×720, card top 96 / bottom 884 (cao 788), nút "Vào ca làm việc" top 803 / bottom 851 → **hoàn toàn ngoài viewport**, người dùng phải cuộn trong container mới thấy CTA. Tại 1280×800 nút vẫn bị cắt (ảnh chụp). Đây là bước bắt buộc để vào ca nên là điểm rơi UX đáng kể cho laptop 768/800 px.
- **WCAG/Standard:** WCAG 1.4.10 Reflow (nội dung không mất); UX best practice (above-the-fold primary CTA).
- **Recommendation:** Compact theo chiều cao viewport: giảm logo (dùng `sm:size-24`/ẩn ở màn thấp), giảm nhịp keypad (`h-12`), hoặc dùng `max-h` + `overflow-y-auto` gọn cho card và sticky CTA dưới keypad; test 1366×768, 1280×720.
- **Suggested command:** `/impeccable adapt`

#### [P2] POS khoá cứng min-width 320 + 320 px, cắt giao diện dưới ~660 px

- **Location:** `features/pos/components/pos-view.tsx:261` (`min-w-[320px]` panel menu), `:285` (`minSize="320px"` panel order), nằm trong `routes/_app.tsx:21` (`main` `overflow-hidden`).
- **Category:** Responsive
- **Impact:** Ở viewport < ~660 px (điện thoại/tablet dọc nhỏ), hai panel không thể cùng nằm ngang; panel phải bị cắt mà không có horizontal scroll → không đọc được bill/không thao tác được. Tablet ≥ 768 px và desktop vẫn chạy.
- **WCAG/Standard:** WCAG 1.4.10 Reflow; 1.4.4 Resize Text.
- **Recommendation:** Cho POS một breakpoint xếp chồng dưới `md` (menu + bill chuyển thành tab/drawer), hoặc chỉ áp `min-w` từ `md:` trở lên.
- **Suggested command:** `/impeccable adapt`

#### [P2] Font payload nặng trên màn đăng nhập

- **Location:** `apps/web/src/index.css:4-14` (11 `@import` fontsource: Be Vietnam Pro 400/500/600/700/800, JetBrains Mono 400/500/600/700, Cormorant Garamond 500/600).
- **Category:** Performance
- **Impact:** Đo live login: **12 file woff2 = 218,828 bytes (~219 KB)**, chiếm ~43% tổng transfer 507,876 bytes; tải cả `latin-ext` và 3 weight mono dù màn login chỉ dùng 400/500/700 + mono 400/500/700. FCP đo được 488–532 ms (tốt), nhưng tải font nặng không cần thiết trên thiết bị POS/LAN yếu.
- **WCAG/Standard:** Không phải WCAG; Core Web Vitals / performance budget.
- **Recommendation:** Bỏ weight 500/600 ít dùng khỏi CSS import (giữ 400/700), dùng variable font hoặc subset `vietnamese` + `latin`; chỉ import JetBrains Mono 400/600; kiểm tra lại weight thực dùng toàn app.
- **Suggested command:** `/impeccable optimize`

#### [P2] Clock cập nhật mỗi giây đặt state ở component header

- **Location:** `components/layout/pos-header.tsx:46-62` (setInterval 1000 ms → `setTime`); `features/auth/components/auth-header.tsx:14-33`.
- **Category:** Performance
- **Impact:** Mỗi giây re-render toàn bộ header POS (brand, nav, guest-inbox hook + badge, 5 nút điều khiển) — lãng phí CPU pin/CPU tablet suốt ca dài. Nên tách thành component `Clock` nhỏ hoặc dùng `useSyncExternalStore`/render text trực tiếp.
- **WCAG/Standard:** Không phải WCAG; React render performance.
- **Recommendation:** Tách `<HeaderClock />` riêng để chỉ subtree clock re-render; hoặc set `setInterval` trong component con chỉ chứa `<span>` thời gian.
- **Suggested command:** `/impeccable optimize`

#### [P2] Reduced motion chưa được phủ đầy đủ

- **Location:** `apps/web/src/index.css:226-233` chỉ tắt 4 class `.animate-pin-shake`, `.animate-pop-in`, `.animate-pulse`, `.animate-ping`. Còn lại: 38 chỗ `animate-in`/`animate-out` (ví dụ `features/pos/components/payment-dialog.tsx:164`, `item-picker-dialog.tsx:299`, `components/feedback/error-toast.tsx:16`), 75 chỗ `active:scale-*`, `components/ui/drawer.tsx:122` (`transition-[transform,height,opacity,filter]`), overlay `backdrop-blur`. `tw-animate-css@1.4.0` không có rule `prefers-reduced-motion` (grep 0).
- **Category:** Accessibility / Performance
- **Impact:** Người dùng bật giảm chuyển động vẫn thấy dialog/toast zoom-fade, nút scale, drawer trượt; chỉ có rung PIN và pulse bị tắt.
- **WCAG/Standard:** WCAG 2.3.3 Animation from Interactions (AAA); best practice `prefers-reduced-motion`.
- **Recommendation:** Thêm `@media (prefers-reduced-motion: reduce)` toàn cục tắt `animate-in/out`, `transition`, `active:scale` (hoặc dùng `motion-safe:`); hoặc set `MotionConfig reducedMotion="user"`.
- **Suggested command:** `/impeccable animate`

#### [P2] Nội dung bịa/không nguồn, component mock chết và chuỗi tiếng Anh sót lại

- **Location:**
  - `features/auth/components/auth-header.tsx:54`: `· Chi nhánh Tây Hồ` hard-code dù store profile chỉ trả về `store_name` (`features/store/api/use-store-profile.ts`).
  - `features/tables/components/table-card.tsx:79`: `Khu vực chính` hard-code cho mọi bàn; model `TablesTableResponse` và `FloorTable` (`features/tables/lib/floor.ts:10-17`) không có trường khu vực.
  - `features/pos/components/pos-terminal-view.tsx:7-33`: component mock chết (`mockProducts`, "Doanh thu hôm nay 4.850.000₫", "Đơn đã thanh toán 68", "Khách đang phục vụ 14"), không được route/import nào dùng; là consumer duy nhất của `components/feedback/placeholder-page.tsx` (badge mặc định `Sẵn sàng kết nối API` tại `:35`).
  - Chuỗi tiếng Anh trong primitive dùng chung: `components/ui/dialog.tsx:73` (`sr-only` "Close"), `components/ui/sheet.tsx:73` ("Close"), `components/ui/spinner.tsx:6` (`aria-label="Loading"`), `components/ui/pagination.tsx:67,72,85,90` ("Previous/Next/Go to previous page/Go to next page"), `components/ui/command.tsx:36` ("Search for a command to run..."), `features/catalog/components/linker-view.tsx:204` ("Live POS Sync").
- **Category:** Implementation Integrity
- **Impact:** Người dùng thấy thông tin chi nhánh/khu vực không đến từ dữ liệu (sai khi đổi chi nhánh, gây mất niềm tin); code chết + số liệu giả dễ bị nhầm là thật khi mở rộng; chuỗi tiếng Anh lọt vào UI/ARIA tiếng Việt.
- **WCAG/Standard:** Không trực tiếp (trừ aria-label tiếng Anh → 3.1.2 Language of Parts); chất lượng sản phẩm.
- **Recommendation:** Bỏ text chi nhánh hard-code hoặc lấy từ profile; bỏ "Khu vực chính" hoặc thêm trường `area`; xoá `pos-terminal-view.tsx` + `placeholder-page.tsx` nếu không dùng; dịch các chuỗi primitive sang tiếng Việt (`Đóng`, `Đang tải`, v.v.).
- **Suggested command:** `/impeccable clarify`

### P3 — Polish

#### [P3] Hard-code hex ngoài token trong canvas/print QR

- **Location:** `features/tables/components/table-qr-dialog.tsx:536,540,545,551,555,567,572` (canvas vẽ QR card: `#ffffff`, `#d8c9b6`, `#4a2310`, `#e2d6c6`, `#2b1810`, `#6f5a4b`); `apps/web/src/index.css:246-314` (print styles hard-code `#2b1810`, `#4a2310`, `#6f5a4b`, `#d8c9b6`). (QR `bgColor="#ffffff" fgColor="#000000"` là chủ đích để máy quét đọc.)
- **Category:** Theming
- **Impact:** Nếu đổi token brand/theme, bản in QR sẽ lệch màu mà test contrast/palette không bắt được. Print/QR cần nền sáng nên chấp nhận được, nhưng nên khai báo thành hằng số/`@theme` riêng cho print.
- **WCAG/Standard:** Không; design-system drift.
- **Recommendation:** Đưa palette in vào token print riêng (hoặc hằng số dùng chung), comment rõ "print-only"; giữ QR đen/trắng.
- **Suggested command:** `/impeccable document`

#### [P3] Primitive design-system và dependency bị bỏ không / component chết

- **Location:** `components/ui/dropdown-menu.tsx`, `tabs.tsx`, `tooltip.tsx`, `command.tsx`, `drawer.tsx` có **0 consumer** trong `src` (grep import); `apps/web/package.json:29` khai báo `"motion": "^13.4.0"` nhưng chỉ được import bởi `components/ui/ripple-button.tsx:1` và `components/ui/counting-number.tsx:7`, cả hai đều không được dùng; `features/pos/components/pos-terminal-view.tsx` + `components/feedback/placeholder-page.tsx` chết.
- **Category:** Implementation Integrity
- **Impact:** Bề mặt bảo trì/bundle dependency tăng, dễ trùng lặp giải pháp (menu tự dựng ở `table-card.tsx:224-305` thay vì `dropdown-menu` có sẵn).
- **WCAG/Standard:** Không.
- **Recommendation:** Xoá primitive/dependency/component không dùng, hoặc dùng chúng cho các overlay/table menu hiện có; thêm lint/CI check import unused.
- **Suggested command:** `/impeccable distill`

#### [P3] Primitive Tabs chưa dùng có contrast label chưa đạt AA

- **Location:** `components/ui/tabs.tsx:59` (`text-foreground/60` cho tab inactive).
- **Category:** Theming / Accessibility
- **Impact:** Tính theo token light: `#2b1810` ở 60% trên `--background` `#f7f2ea` = **4.34:1**, trên `--card` `#fffdf9` = **4.46:1**, dưới 4.5:1 cho text 14 px. Primitive chưa được dùng nên chưa ảnh hưởng prod, nhưng sẽ fail ngay khi dùng.
- **WCAG/Standard:** WCAG 1.4.3 Contrast (Minimum).
- **Recommendation:** Dùng `text-muted-foreground` (5.29–6.38:1) thay `text-foreground/60`; xoá primitive nếu không dùng.
- **Suggested command:** `/impeccable colorize` hoặc `/impeccable polish`

#### [P3] Phân cấp heading có lỗ hổng, một số trang không có h1

- **Location:** Toàn `src` chỉ có 7 `<h1>` cho ~20 route (POS `/`, `/shift`, `/history` không có `h1`); `features/shift/components/shift-view.tsx:32` dùng `<h3>` làm tiêu đề lỗi trang; dialog dùng `<h3>` trực tiếp (`open-shift-dialog.tsx:64`, `cash-count-dialog.tsx:64`); `features/pos/components/menu-item-card.tsx:80` dùng `<h4>` không có `h3` cha; `features/staff/components/staff-table.tsx:29` cột hành động `<th>` rỗng, table không có `<caption>`/`scope`.
- **Category:** Accessibility
- **Impact:** Điều hướng bằng heading trên trình đọc màn hình bị nhảy cấp; trang chính không có heading cấp 1.
- **WCAG/Standard:** WCAG 1.3.1 Info and Relationships; 2.4.6 Headings and Labels.
- **Recommendation:** Mỗi route có `h1` (có thể `sr-only` nếu thiết kế không muốn), dialog dùng `h2`/`DialogTitle`, card món dùng `h3`; thêm `<caption class="sr-only">` + `scope="col"` cho bảng.
- **Suggested command:** `/impeccable polish`

#### [P3] Chữ 11–12 px phổ biến và blur toàn màn hình

- **Location:** `index.css:24-27` (`--text-3xs: 0.6875rem` = 11 px, `--text-2xs: 0.75rem` = 12 px); 31 chỗ `text-3xs` + 143 chỗ `text-2xs` (non-test), gồm nhãn phím PIN `pin-pad.tsx:106,129`, metadata bàn `table-card.tsx:145`, tag KDS `queue-column.tsx:85`, `pos-header.tsx:88`; 32 chỗ `backdrop-blur` phủ toàn màn hình (ví dụ `lock-overlay.tsx:61` `backdrop-blur-md`, `payment-dialog.tsx:164`, `item-picker-dialog.tsx:299`, `table-qr-dialog.tsx:204`).
- **Category:** Accessibility / Performance
- **Impact:** 11–12 px khó đọc ở khoảng cách quầy và trên tablet POS (không phá chuẩn 1.4.4 vì zoom in-app/browser vẫn dùng được); blur full-screen trên tablet yếu tốn GPU mỗi lần mở dialog.
- **WCAG/Standard:** Không trực tiếp (khuyến nghị tối thiểu 14–16 px cho UI vận hành).
- **Recommendation:** Nâng text-3xs lên 12 px và chỉ dùng cho metadata phụ; thay `backdrop-blur-md` toàn màn bằng `backdrop-blur-xs` hoặc bỏ blur, giữ scrim đặc (đã có `--scrim`).
- **Suggested command:** `/impeccable typeset` / `/impeccable optimize`

---

## Patterns & Systemic Issues

1. **Overlay/modal không dùng chung một primitive:** 26 overlay tự dựng thay vì `components/ui/dialog.tsx` (chỉ 1 overlay dùng `Dialog`); hậu quả kéo theo: 8 thiếu dialog role, 0 focus trap/restore, 6 nút đóng thiếu tên, 2 kiểu backdrop khác nhau, nhân đôi logic Escape. Đây là nguyên nhân gốc của phần lớn P1.
2. **Focus style không có chuẩn chung:** 17 chỗ `focus:ring-*/20|30` + nhiều `focus:outline-none` không thay thế; pattern lặp ở auth, POS, tables, catalog, staff.
3. **Chọn-trạng-thái tự chế:** workspace picker, category pills, segmented controls, table menu tự dựng đều không dùng `aria-pressed`/Base UI primitives; ARIA `tab` bị gán cho link điều hướng ở 4 nơi.
4. **Nhãn form không nhất quán:** chỗ đúng (`<Field label htmlFor>`) chỗ sai (label chết/placeholder-only) ngay trong POS và shift.
5. **Nội dung tĩnh mô phỏng dữ liệu:** "Chi nhánh Tây Hồ", "Khu vực chính", mock dashboard, "Live POS Sync" — dấu vết scaffold/demo còn sót trong code sản phẩm.
6. **Motion/theme guard chỉ phủ một phần:** token màu rất tốt, nhưng `prefers-reduced-motion` chỉ phủ 4 class; hard-code palette chỉ nằm ở print/QR (biên chấp nhận được nhưng cần tách token).

---

## Positive Findings

- **Token system + guard tests:** `apps/web/src/index.css:88-178` định nghĩa đầy đủ token cho cả light/dark; `lib/no-raw-palette.test.ts` chặn palette Tailwind thô trong toàn bộ `src` (detector source 0 finding); `lib/theme-contrast.test.ts` kiểm 4.5:1 cho các cặp token chính trong cả 2 theme.
- **Dark mode hoạt động thật:** render live `pos_theme=dark` áp `html.dark`, chữ/layer/nút đều đổi màu tương ứng, ảnh chụp 1280 và 390 không lỗi contrast rõ rệt.
- **Không tràn ngang trên mobile (login):** đo 390×844 `scrollWidth = clientWidth = 390`, không phần tử nào vượt viewport; 200% cỡ chữ cũng không tràn ngang (chỉ tăng chiều cao cuộn).
- **Performance nền tốt:** code-splitting theo route (TanStack Router autoCodeSplitting), React Compiler bật (`vite.config.ts` babel preset), ảnh menu lazy-load (`menu-item-card.tsx:53`, `item-card.tsx:25`, `availability-item-card.tsx:19`), FCP live ~490 ms, JS ~142 KB nén, tổng DOM login ~148 node.
- **Accessibility có nền tảng:** 166 `aria-label`/`aria-labelledby` trong code; hầu hết dialog `role="dialog" aria-modal="true" aria-labelledby`; nút keypad PIN 56–64 px, có `aria-label` "Số n", "Xóa toàn bộ mã PIN", "Xóa 1 ký tự"; phím tắt vật lý cho keypad; ErrorToast dùng `role="alert"`/`status`; bảng nhân viên cuộn ngang có `overflow-x-auto`.
- **Nhãn tiếng Việt đặc thù POS** nhất quán ("Vào ca làm việc", "Sơ đồ bàn", "Pha chế KDS", "VietQR") và keypad lớn phù hợp thao tác cảm ứng.

---

## Recommended Actions

1. **[P1] `/impeccable polish`**: Thống nhất toàn bộ 26 overlay về primitive `Dialog`/`Sheet` (hoặc tạo `ModalShell` chung có focus trap/restore + Escape + `role="dialog" aria-modal`); thêm `aria-label="Đóng"` cho 6 nút đóng; bổ sung `aria-pressed`/radio cho workspace picker.
2. **[P1] `/impeccable polish`**: Chuẩn hoá focus ring dùng token đặc `ring`/`outline` (bỏ `ring-*/20`, thay `focus:outline-none` bằng `focus-visible:ring-ring`), đo lại contrast ≥ 3:1 trên cả light/dark.
3. **[P2] `/impeccable adapt`**: Xử lý chiều cao màn đăng nhập (CTA "Vào ca làm việc" phải thấy ở 1280×720) và breakpoint xếp chồng cho POS dưới `md`; đồng thời nâng touch target các nút thao tác < 44 px.
4. **[P2] `/impeccable polish`**: Sửa nhãn form (search món, ghi chú, số tiền đầu ca, login code quản lý), `aria-live`/`role="alert"` cho PIN/đăng nhập/khoá, bỏ `role="tab"` trên link điều hướng; chuẩn hoá heading.
5. **[P2] `/impeccable clarify`**: Xoá/bỏ hard-code "Chi nhánh Tây Hồ", "Khu vực chính"; xoá `pos-terminal-view.tsx` + `placeholder-page.tsx`; dịch chuỗi tiếng Anh còn sót trong `components/ui`.
6. **[P2] `/impeccable optimize`**: Giảm 12 file font (~219 KB) xuống các weight/suset cần thiết; tách clock header thành component riêng; phủ `prefers-reduced-motion` cho `animate-in`/`active:scale`.
7. **[P3] `/impeccable document` / `/impeccable distill`**: Tách token cho print/QR; xoá primitive và `motion` không dùng; sửa contrast `components/ui/tabs.tsx:59`; nâng chữ 11 px lên 12 px, giảm blur toàn màn.
8. **[P3] `/impeccable polish`**: Chốt lại sau các bước trên (chạy lại audit để đo điểm).

> You can ask me to run these one at a time, all at once, or in any order you prefer.
>
> Re-run `/impeccable audit` after fixes to see your score improve.

---

## Save the Report

Báo cáo này được lưu trực tiếp tại `docs/reports/2026-12-23-impeccable-audit-web-pos.md` (thay cho bước `impeccable audit-storage write` để tuân thủ ràng buộc chỉ tạo đúng 1 file mới trong repo).

**Meta:** `{"target":"apps/web","title":"The MAY Coffee — POS staff web","total_score":12,"max_score":20,"p0_count":0,"p1_count":4,"p2_count":10,"p3_count":5}`

**Detector:** source 0 finding (938 files, regex-only) · live URL (Playwright Chromium via `--cdp`, 1280×800 & 390×844) 1 advisory `cream-palette` — verified false positive per brand brief (`docs/design-system/pos-cafe/DESIGN.md:186`). Direct URL scan without `--cdp` did not run (Chromium sandbox).
