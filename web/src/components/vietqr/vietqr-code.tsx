import type { ReactElement } from "react";
import { QRCodeSVG } from "qrcode.react";
import { cn } from "@/lib/utils";

/**
 * Draws a VietQR payload. Always black on white with a quiet zone, whatever
 * the theme: bank apps read dark modules on a light background. The 4-module
 * quiet zone (ISO/IEC 18004) is painted by the QR itself in the background
 * colour, so there is no extra padding around it: anything outside the white
 * square would be the (possibly dark) theme.
 */
export function VietQrCode({ payload, size = 224, className }: { payload: string; size?: number; className?: string }): ReactElement {
  return (
    <div className={cn("inline-flex overflow-hidden rounded-xl bg-white", className)}>
      <QRCodeSVG value={payload} size={size} level="M" marginSize={4} bgColor="#ffffff" fgColor="#000000" title="VietQR" />
    </div>
  );
}
