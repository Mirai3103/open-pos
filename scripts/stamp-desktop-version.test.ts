import { describe, expect, it } from "bun:test";
import { extractWindowsNumericVersion } from "./stamp-desktop-version";

describe("extractWindowsNumericVersion", () => {
  it("extracts 3-part numeric semver from release and prerelease tags", () => {
    expect(extractWindowsNumericVersion("v1.2.3")).toBe("1.2.3");
    expect(extractWindowsNumericVersion("1.2.3")).toBe("1.2.3");
    expect(extractWindowsNumericVersion("v2.0.1-rc.1")).toBe("2.0.1");
    expect(extractWindowsNumericVersion("v0.0.0-dev.abc123")).toBe("0.0.0");
  });

  it("falls back to 0.0.0 for non-semver labels", () => {
    expect(extractWindowsNumericVersion("dev")).toBe("0.0.0");
    expect(extractWindowsNumericVersion("")).toBe("0.0.0");
  });
});
