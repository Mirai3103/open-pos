# Promotion campaigns — design

Status: approved 2026-12-27. Date: 2026-12-27.

"Decided" marks what the owner chose. "Call" marks a proposal made while designing, open to correction.

## 1. Intent

A manager creates a **Campaign** ("Mừng khai trương") holding one or more **Promotions**. The POS applies them automatically, so cashiers neither remember nor calculate discounts, and the owner can see what each Campaign cost. (The why is our reading; the owner has not contradicted it.)

There is no discount capability today. `docs/domain-rationale/02` excluded one from the MVP; this work deliberately changes that. The cafe is not live, so breaking API and schema changes are acceptable.

### Goals

- Decided: percentage or fixed-amount discounts, on item prices or on the whole bill.
- Decided: conditions on bill total (from/to), dates (from/to), and weekly time windows, e.g. every Wednesday 11:00–15:00.
- Correct money through commit, split, merge, session merge, cancellation, comp, withdrawal, payment void and refund.
- Discounts visible per bill and reported per Campaign.

### Non-goals

- Decided: voucher codes.
- Combos, buy-X-get-Y, loyalty benefits. (Manual cashier discounts were originally a non-goal here and were superseded by [2026-12-28-manual-discount-and-order-note-design.md](./2026-12-28-manual-discount-and-order-note-design.md) and ADR-102.)
- Struck-through prices or promotion badges on the POS menu or guest menu.
- Building the printed customer receipt (delivered separately, ADR-091). This work only adds the discount lines to the pre-check, payment receipt and reprint: item discounts under their line, then subtotal, reductions and amount due, as in 5.2.
- Kitchen tickets do not change, and cup labels keep showing the menu price.

### Anti-goals

- Refunding more than the customer paid.
- Rewriting the price of a Committed Item, or changing a bill after money was taken.
- Using Comp to represent a discount.

## 2. Approaches

1. **Discount lines allocated to charges (decided).** Menu prices stay immutable; each Check stores its applied discounts and how much falls on each Charge Allocation. Exact refunds and reports; touches the most code.
2. **One discount total on the Check.** Fewer tables, but item cancellations and refunds must re-divide it, and per-item profit is wrong.
3. **Write the discounted price into the Committed Item.** Rejected: loses the menu price, breaks snapshot immutability, cannot represent a bill discount across split or merge.

## 3. Rules

### 3.1 Campaign and Promotion

A **Campaign** has a name, a start date, an optional inclusive end date, and an enabled switch.

A **Promotion** belongs to one Campaign and has:

| Field | Rule |
|---|---|
| Name | Required; shown on the bill |
| Enabled | Effective only when the Campaign is enabled too |
| Scope | `ITEM` or `BILL` |
| Value | Percent, whole 1–100; or a positive whole-VND amount |
| Maximum discount | Optional; `BILL` percent only (call) |
| Targets | `ITEM` only: whole menu, or any mix of categories and menu items |
| Bill total | Optional minimum and/or maximum, both inclusive; allowed on both scopes |
| Dates | Optional; must lie within the Campaign's dates. Blank follows the Campaign |
| Weekly windows | Zero or more of weekday + start + end. None means all day, every day |

- A window includes its start and excludes its end: 11:00–15:00 covers 14:59 and not 15:00. The end may be 24:00. A window cannot cross midnight; use two windows. One form entry may select several weekdays.
- All dates and windows use the cafe's timezone, fixed at UTC+7 on the server (call). Client offsets are never used for eligibility.
- Category targets match the item's category when the item is committed.
- An archived Campaign or Promotion stops applying and leaves the default list, but history survives. There is no hard delete.

### 3.2 Choosing discounts (decided: one per item, then one per bill)

1. **Subtotal** = menu-price total, including modifier surcharges, of the Check's charged units. Cancelled and withdrawn units do not count. Comped units still count, so the cafe's mistake cannot cost the customer a threshold (call).
2. For each line, choose the single eligible `ITEM` Promotion giving the largest discount. A fixed amount applies per unit. A unit's discount never exceeds its price including surcharges.
3. **Net** = the remaining charge after item discounts.
4. Choose the single eligible `BILL` Promotion giving the largest discount on Net, capped by its maximum and by Net.
5. Ties go to the earliest-created Promotion, then the lowest id.

Bill-total conditions always test Subtotal, before any discount, so the result is not circular. Comped units receive no discount.

Percent discounts round **up to the next 1.000đ** (decided): per unit for `ITEM`, once on the total for `BILL`. The maximum discount, the unit price and Net still cap the result after rounding. Fixed amounts are not rounded. Bill discounts are allocated to lines in proportion to their net amounts, using largest remainder with a stable tie-break, so allocations sum exactly.

### 3.3 Which moment counts

- Item Promotion: the item's commit time. For a guest QR order, the time the guest submitted it, not when staff accepted it (call). This moment is stored per item, because later recalculations need it.
- Bill Promotion: the time the Check opened. If accepting a guest order opens the Check, the guest's submission time (call). A Check created by a split inherits its source's time. A merged Check uses the earliest time among its sources (call).

An order placed at 14:50 and paid at 15:10 keeps its 11:00–15:00 discount. Items committed later to the same Check are judged at their own time for item Promotions, while the bill Promotion still uses the Check's opening time.

### 3.4 Recalculate, then lock

- **Before the first Payment**, every change to charges (commit, cancellation, comp, withdrawal, split, merge, session merge) recalculates the whole Check using current Promotion definitions and the moments in 3.3.
- Editing a Promotion does not itself touch open Checks. The edit takes effect at the Check's next recalculation. Recording a Payment never recalculates, so the amount shown is the amount collected.
- **The first Payment locks the discounts**, permanently, even if that Payment is later voided. Settlement without a Payment also locks them.
- If items are committed to a locked but still open Check, the new lines may receive item Promotions; existing discounts and the bill Promotion do not change (call). Bill-total conditions then use the Subtotal including the new lines.
- Split and Check merge remain forbidden after Payment, as today. If a session merge folds Checks and any of them is locked, all discount rows move with their allocations, nothing is recalculated, and the result is locked.

### 3.5 Corrections

- Before locking: the affected unit is removed at menu price and discounts are recalculated on what remains. The bill may lose a threshold through a Cancellation.
- After locking: discount rows never change. The adjustment equals the unit's net charge: menu price minus its share of the discounts. Existing thresholds are not re-tested.
- Per-unit shares come from the line's remaining discount and remaining quantity, rounded down, with the last unit taking the remainder. Correcting every unit therefore removes exactly the line's net charge.
- Post-sale Comp follows the after-lock rule. Refund capacity derives from the net adjustment, never the menu price.
- A Remake stays free and carries no discount.

### 3.6 Free bills

If discounts bring a Check to zero, it settles in the same transaction with the acting staff and current Shift as evidence, following the existing zero-balance rule. Its state cannot be OPEN with zero balance. A net-zero correction is still recorded, so an adjustment amount of zero becomes legal.

## 4. Data and invariants

New records (names are the builder's):

- Campaigns, Promotions, Promotion targets, Promotion weekly windows.
- **Check Discount**: Check, Promotion reference, and a snapshot of Campaign name, Promotion name, scope, kind, value and cap.
- **Check Discount Allocation**: Check Discount, Charge Allocation, amount.
- **Discount release**: after locking, how much of each Check Discount Allocation a Charge Adjustment consumed. Needed for remaining per-unit shares and Campaign reporting.
- On Check: the discount evaluation time and the lock time.

The Check equation becomes:

```
charge = menu-price allocations − discount allocations − live adjustments
```

Before locking, adjustments hold menu price and discounts cover only remaining units. After locking, adjustments hold net price and discounts are fixed. The same equation holds in both phases, and every existing invariant check must use it. Completed Sale projections apply it too and still exclude post-sale adjustments.

Affected calculations include: `sales` (`financials`, `projection`, `commit`, `payments`, `check_restructuring`, `session_merge`, `checkout_recovery`, `comp`, `refund`, `payment_void`), `preparation` (`cancel_charges`, `cancel_resolve`), `guestorder` reads, `reports`, and `inventory` gross profit.

All four money paths, sales, preparation, preview and guest acceptance, must share one pure calculation. Its package location is the builder's choice; existing slice boundaries must hold. Money stays whole-VND integers with overflow checks. Existing Check, Session and Shift lock order must not change; Promotion definitions are read without joining that order.

## 5. What people see

### 5.1 Management

A "Khuyến mãi" page in the Thực đơn group of `/manage`, guarded by a new manager-only capability `promotions.administer` (call). It is always available, with no Store Feature switch: having no Campaign means having no discounts (call).

```
[+ Tạo chương trình]  Tất cả · Đang chạy · Đã kết thúc      [ ] Hiện đã lưu trữ
Mức giảm  Khuyến mãi     Áp dụng cho       Điều kiện               Thời gian
Mừng khai trương  Đang chạy  01/01 – 31/01/2027      + Thêm khuyến mãi  [on] […]
-20%      Cà phê -20%    Nhóm Cà phê       Mọi bill                11:00–15:00, T4  [on] […]
-10%      Bill lớn -10%  Toàn bill         Bill 150.000–500.000 ₫  Cả ngày, mọi ngày [on] […]
                                           Giảm tối đa 50.000 ₫
```

One table groups promotions under their Campaign (owner, 2026-12-27). Selecting a promotion row edits it; "…" holds Sửa and Lưu trữ. Status filters appear only when Campaigns differ in status. Cells stack on narrow screens.

Campaign status is derived: Sắp chạy, Đang chạy, Đã kết thúc, Đang tắt. The form shows only fields relevant to its scope and value type, and validates on the server too. Create, edit, enable, disable and archive write audit events.

### 5.2 Selling

Applied automatically, with no cashier action:

```
Cà phê sữa  2 × 50.000          100.000
  Cà phê -20%                   -20.000
Bánh        1 × 100.000         100.000
Tạm tính                        200.000
Bill lớn -10%                   -18.000
Phải trả                        162.000
```

- The draft panel shows a server-calculated estimate for the draft joined to its target Check, marked as an estimate because Commit decides. The client never calculates discounts (ADR-053).
- On staff screens, a line with an item discount shows its menu price struck through beside its price after that discount (owner, 2026-12-27). The draft panel takes it from the estimate; bill discounts stay in the totals.
- The guest cart and a guest order awaiting acceptance show menu prices, labelled as before discounts (call). Discounts appear on the guest's bill once staff accept.
- Check panel, payment dialog, QR amount, completed-sale details and the guest's bill show the charge after discount, with discount lines where the view itemizes.

### 5.3 Reports

- Gross sales stay at menu price. A new discount figure sits beside Comp: `net revenue = gross − discount − comp`. This applies to overview, daily, hourly, service mode, products, shift handover, Excel and print.
- Inventory gross profit uses revenue after discount.
- A Campaign report for the chosen period lists each Campaign and its Promotions with number of bills and total discounted. It uses Completed Sales and their completion time, like existing revenue reports, and excludes discounts on cancelled units. A bill using two Promotions counts once for the Campaign.
- Discounts on comped units are counted as discount, and the Comp as the net remainder.
- Loss figures for cancelled and wasted items remain at menu price (call); Comp uses the adjustment amount.

## 6. Documentation and testing

Update `CONTEXT.md` (Campaign, Promotion, Check Discount; revised "avoid" notes), `docs/domain-rationale/02`, and add an ADR covering allocation, moments and locking.

Tests must cover: window and date boundaries at UTC+7; best-of selection and ties; allocation sums; every charge-changing command before and after lock; partial payment followed by more items; session merge with a locked Check; voided first Payment; full cancellation of a multi-unit discounted line after payment; zero-charge bills; edits during an open Check; concurrent payment and commit; and reports reconciling to Check charges.

Regression example: 2 × 50.000 at -20% plus 1 × 100.000, then -10% on the bill. Charge 162.000; allocated bill discount 8.000 and 10.000. After full payment, cancelling the 100.000 item yields a refund of 90.000.

## 7. Rounding (decided)

Percent discounts round up to the next 1.000đ, so the customer never gets less than the advertised percentage and totals stay payable in cash. Rejected: rounding down (cheap items could get no discount) and exact amounts (totals such as 24.650). Refunds of single items may still be uneven, because a bill discount is divided across lines.

## 8. Left to the builder

Table and endpoint names, package layout, query strategy, component structure, form layout and task order, within the rules above and existing repository conventions.
