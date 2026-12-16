export type BrandLogoAsset =
  | { kind: "svg-inline"; viewBox: string; innerHtml: string }
  | { kind: "img"; src: string };

export interface BrandRuntimeConfig {
  storeName: string;
  appName: string;
  logoFull: BrandLogoAsset;
  logoMark: BrandLogoAsset;
}

declare const __BRAND_CONFIG__: BrandRuntimeConfig | undefined;

const FALLBACK_BRAND: BrandRuntimeConfig = {
  storeName: "The MAY Coffee",
  appName: "Open POS",
  logoFull: { kind: "svg-inline", viewBox: "0 0 100 100", innerHtml: "" },
  logoMark: { kind: "svg-inline", viewBox: "0 0 100 100", innerHtml: "" },
};

const resolved: BrandRuntimeConfig =
  typeof __BRAND_CONFIG__ !== "undefined" ? __BRAND_CONFIG__ : FALLBACK_BRAND;

/**
 * The brand name: the label of the brand logo artwork, and the fallback
 * store name before the server has answered (see useStoreName).
 */
export const BRAND_NAME = resolved.storeName;

/** The software display name (e.g. "Open POS"). */
export const APP_NAME = resolved.appName;

/** Resolved build-time brand logo assets (full and compact mark). */
export const BRAND_LOGOS = {
  full: resolved.logoFull,
  mark: resolved.logoMark,
} as const;
