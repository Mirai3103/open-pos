import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { destFor, isTarget, srcFor, syncDist } from "./copy-web-dist.ts";

let root: string;
let src: string;
let dest: string;

function write(file: string, content: string) {
  mkdirSync(path.dirname(file), { recursive: true });
  writeFileSync(file, content);
}

beforeEach(() => {
  root = mkdtempSync(path.join(tmpdir(), "copy-web-dist-"));
  src = path.join(root, "src");
  dest = path.join(root, "dest");
  mkdirSync(src, { recursive: true });
  mkdirSync(dest, { recursive: true });
});

afterEach(() => {
  rmSync(root, { recursive: true, force: true });
});

describe("syncDist", () => {
  test("copies every file and subfolder from src into dest", () => {
    write(path.join(src, "index.html"), "<html>new</html>");
    write(path.join(src, "assets", "a.js"), "console.log(1)");

    syncDist(src, dest);

    expect(readFileSync(path.join(dest, "index.html"), "utf8")).toBe("<html>new</html>");
    expect(readFileSync(path.join(dest, "assets", "a.js"), "utf8")).toBe("console.log(1)");
  });

  test("removes files in dest that are not in src", () => {
    write(path.join(src, "index.html"), "<html></html>");
    write(path.join(dest, "assets", "old.js"), "stale");

    syncDist(src, dest);

    expect(existsSync(path.join(dest, "assets", "old.js"))).toBe(false);
  });

  test("keeps dest/.gitkeep", () => {
    write(path.join(src, "index.html"), "<html></html>");
    write(path.join(dest, ".gitkeep"), "");

    syncDist(src, dest);

    expect(existsSync(path.join(dest, ".gitkeep"))).toBe(true);
  });

  test("throws when src has no index.html and leaves dest untouched", () => {
    write(path.join(src, "assets", "a.js"), "x");
    write(path.join(dest, "index.html"), "<html>old</html>");

    expect(() => syncDist(src, dest)).toThrow(/index\.html/);
    expect(readFileSync(path.join(dest, "index.html"), "utf8")).toBe("<html>old</html>");
  });
});

describe("destFor", () => {
  test("maps each target to its Go embed directory", () => {
    expect(destFor("/r", "server")).toBe(path.join("/r", "apps", "server", "internal", "webui", "dist"));
    expect(destFor("/r", "desktop")).toBe(path.join("/r", "apps", "desktop", "frontend", "dist"));
    expect(destFor("/r", "guest")).toBe(path.join("/r", "apps", "server", "internal", "guestui", "dist"));
  });

  test("maps each target to its frontend dist source directory", () => {
    expect(srcFor("/r", "server")).toBe(path.join("/r", "apps", "web", "dist"));
    expect(srcFor("/r", "desktop")).toBe(path.join("/r", "apps", "web", "dist"));
    expect(srcFor("/r", "guest")).toBe(path.join("/r", "apps", "guest", "dist"));
  });

  test("isTarget accepts only known targets", () => {
    expect(isTarget("server")).toBe(true);
    expect(isTarget("desktop")).toBe(true);
    expect(isTarget("guest")).toBe(true);
    expect(isTarget("toString")).toBe(false);
    expect(isTarget("web")).toBe(false);
  });
});
