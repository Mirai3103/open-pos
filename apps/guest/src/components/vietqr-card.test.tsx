import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { VietQrCard } from "./vietqr-card";

const vietqr = {
  bank_bin: "970422",
  bank_short_name: "MB",
  account_number: "0123456789",
  account_name: "QUAN CA PHE",
  transfer_reference: "TT8K2M",
  amount_vnd: 85_000,
};

describe("VietQrCard", () => {
  it("offers copying the account number, reference and amount", () => {
    const html = renderToString(<VietQrCard vietqr={vietqr} />);

    expect(html).toContain('aria-label="Sao chép số tài khoản"');
    expect(html).toContain('aria-label="Sao chép nội dung chuyển khoản"');
    expect(html).toContain('aria-label="Sao chép số tiền"');
  });

  it("offers saving the QR when one can be built", () => {
    const html = renderToString(<VietQrCard vietqr={vietqr} />);

    expect(html).toContain("Lưu mã QR");
  });

  it("hides saving when no QR can be built", () => {
    const html = renderToString(<VietQrCard vietqr={{ ...vietqr, amount_vnd: 0 }} />);

    expect(html).not.toContain("Lưu mã QR");
    expect(html).toContain('aria-label="Sao chép số tài khoản"');
  });
});
