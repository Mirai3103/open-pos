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

export const BRAND_NAME = resolved.storeName;
export const BRAND_LOGO_MARK = resolved.logoMark;
