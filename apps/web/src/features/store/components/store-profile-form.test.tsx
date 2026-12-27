import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import type { StoreBank } from "@/api/generated/models";
import { StoreProfileForm, type StoreProfileFormProps } from "./store-profile-form";

const BANKS: StoreBank[] = [{ bin: "970422", code: "MB", short_name: "MBBank", name: "Ngân hàng TMCP Quân đội" }];

const base: StoreProfileFormProps = {
  draft: {
    storeName: "The MAY Coffee",
    address: "",
    hotline: "",
    transferPrefix: "MAY",
    wifiInfo: "The MAY Guest · MK: 12345678",
    receiptFooter: "Cảm ơn quý khách!",
    vietqrEnabled: true,
    bankBin: "970422",
    accountNumber: "0987654321",
    accountName: "Nguyễn Thu Ngân",
  },
  banks: BANKS,
  fieldErrors: {},
  isSaving: false,
  isDirty: true,
  onChange: () => {},
  onSave: () => {},
};

describe("StoreProfileForm", () => {
  it("shows the profile fields and the prefix hint", () => {
    const html = renderToString(<StoreProfileForm {...base} />);
    expect(html).toContain("Tên quán");
    expect(html).toContain("Áp dụng cho đơn tạo sau khi lưu");
    expect(html).toContain("Nhận chuyển khoản VietQR");
  });

  it("previews the folded holder name and the sample QR", () => {
    const html = renderToString(<StoreProfileForm {...base} />);
    expect(html).toContain("NGUYEN THU NGAN");
    expect(html).toContain("Quét thử bằng ứng dụng ngân hàng để kiểm tra tên người nhận trước khi dùng.");
    expect(html).toContain("<svg");
    expect(html).toContain("<title>VietQR</title>");
  });

  it("hides the beneficiary inputs while VietQR is off", () => {
    const html = renderToString(<StoreProfileForm {...base} draft={{ ...base.draft, vietqrEnabled: false }} />);
    expect(html).not.toContain("Số tài khoản");
    // The section icons are svg too, so look for the QR's own title.
    expect(html).not.toContain("<title>VietQR</title>");
  });

  it("puts a server error under its input", () => {
    const html = renderToString(<StoreProfileForm {...base} fieldErrors={{ transferPrefix: "Tiền tố gồm 2 đến 5 chữ cái A–Z, không dấu." }} />);
    expect(html).toContain("Tiền tố gồm 2 đến 5 chữ cái A–Z, không dấu.");
  });

  it("renders the receipt printing info section with wifi and footer fields, counters, and errors", () => {
    const html = renderToString(<StoreProfileForm {...base} />);
    expect(html).toContain("Thông tin in trên hóa đơn");
    expect(html).toContain("Thông tin Wi-Fi");
    expect(html).toContain("Lời chào cuối phiếu");
    expect(html).toContain(`${base.draft.wifiInfo.length}/120 ký tự · In ở cuối phiếu tạm tính và phiếu thanh toán`);
    expect(html).toContain(`${base.draft.receiptFooter.length}/200 ký tự · Tối đa 3 dòng. Để trống sẽ dùng lời chào mặc định.`);
    expect(html).toContain("VD: The MAY Guest · MK: 12345678");
    expect(html).toContain("Cảm ơn quý khách &amp; hẹn gặp lại!");

    const errHtml = renderToString(
      <StoreProfileForm
        {...base}
        fieldErrors={{
          wifiInfo: "Thông tin Wi-Fi chỉ gồm 1 dòng, tối đa 120 ký tự.",
          receiptFooter: "Lời chào cuối phiếu tối đa 3 dòng và 200 ký tự.",
        }}
      />,
    );
    expect(errHtml).toContain("Thông tin Wi-Fi chỉ gồm 1 dòng, tối đa 120 ký tự.");
    expect(errHtml).toContain("Lời chào cuối phiếu tối đa 3 dòng và 200 ký tự.");
  });
});
