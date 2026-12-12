import { BRAND_NAME } from "@/lib/brand";
import { cn } from "@/lib/utils";
import { LOGO_FULL, LOGO_MARK } from "./logo-paths";

export type BrandLogoVariant = "full" | "mark";

/**
 * The MAY Coffee logo, single colour (`currentColor`, default `text-brand`).
 * `full` carries "The" and "COFFEE"; use `mark` under ~48px, where they are illegible.
 * Size it with `className` (e.g. `size-9`).
 */
export function BrandLogo({ variant = "full", className }: { variant?: BrandLogoVariant; className?: string }) {
  const logo = variant === "full" ? LOGO_FULL : LOGO_MARK;
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox={logo.viewBox}
      role="img"
      aria-label={BRAND_NAME}
      fill="currentColor"
      className={cn("shrink-0 text-brand", className)}
    >
      {logo.paths.map((p, i) => (
        <path key={i} d={p.d} fillRule={p.fillRule} transform={p.transform} />
      ))}
    </svg>
  );
}
