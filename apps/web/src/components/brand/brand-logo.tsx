import { BRAND_LOGOS, BRAND_NAME, type BrandLogoAsset } from "@/lib/brand";
import { cn } from "@/lib/utils";

export type BrandLogoVariant = "full" | "mark";

/**
 * Brand logo driven by root `brand.json` (via Vite plugin).
 * - Monochrome SVG renders inline with `fill="currentColor"` (inherits `text-brand`).
 * - PNG or color SVG renders as `<img>` preserving original brand colors.
 */
export function BrandLogo({
  variant = "full",
  className,
  assetOverride,
}: {
  variant?: BrandLogoVariant;
  className?: string;
  assetOverride?: BrandLogoAsset;
}) {
  const logo = assetOverride ?? (variant === "full" ? BRAND_LOGOS.full : BRAND_LOGOS.mark);

  if (logo.kind === "img") {
    return (
      <img
        src={logo.src}
        alt={BRAND_NAME}
        className={cn("shrink-0 object-contain", className)}
      />
    );
  }

  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox={logo.viewBox}
      role="img"
      aria-label={BRAND_NAME}
      fill="currentColor"
      className={cn("shrink-0 text-brand", className)}
      dangerouslySetInnerHTML={{ __html: logo.innerHtml }}
    />
  );
}
