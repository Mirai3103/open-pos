import { describe, it, expect } from "bun:test";
import { renderToString } from "react-dom/server";
import { QRCodeSVG } from "qrcode.react";
import { VietQrCode } from "./vietqr-code";

const PAYLOAD =
  "00020101021238540010A00000072701240006970422011009876543210208QRIBFTTA53037045405450005802VN62130809MAY7K3QX963043079";

function viewBoxSide(html: string): number {
  const match = html.match(/viewBox="0 0 (\d+) \d+"/);
  return Number(match?.[1]);
}

describe("VietQrCode", () => {
  it("keeps the 4-module quiet zone inside the QR, black on white", () => {
    const html = renderToString(<VietQrCode payload={PAYLOAD} size={208} />);
    const bare = renderToString(<QRCodeSVG value={PAYLOAD} size={208} level="M" marginSize={0} />);
    expect(viewBoxSide(html)).toBe(viewBoxSide(bare) + 8);
    expect(html).toContain('fill="#ffffff"');
    expect(html).toContain('fill="#000000"');
    expect(html).toContain("<title>VietQR</title>");
  });
});
