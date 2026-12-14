import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";

function parseArgs(argv: string[]) {
  let binary = "";
  let expectedVersion = "dev";
  let strictBudget = false;
  for (let i = 0; i < argv.length; i++) {
    if (argv[i] === "--binary" && argv[i + 1]) binary = argv[++i];
    else if (argv[i] === "--version" && argv[i + 1]) expectedVersion = argv[++i];
    else if (argv[i] === "--strict-budget") strictBudget = true;
  }
  if (!binary) {
    throw new Error("Usage: bun run scripts/prod-smoke-test.ts --binary <path> --version <ver> [--strict-budget]");
  }
  return { binary, expectedVersion, strictBudget };
}

function getFreePort(): Promise<number> {
  return new Promise((resolvePort, reject) => {
    const srv = createServer();
    srv.listen(0, "127.0.0.1", () => {
      const addr = srv.address();
      if (!addr || typeof addr === "string") {
        srv.close(() => reject(new Error("failed to resolve free port")));
        return;
      }
      const port = addr.port;
      srv.close(() => resolvePort(port));
    });
    srv.on("error", reject);
  });
}

function readRssMiB(pid: number): number | null {
  if (process.platform === "linux") {
    try {
      const status = readFileSync(`/proc/${pid}/status`, "utf8");
      const match = status.match(/^VmRSS:\s+(\d+)\s+kB$/m);
      return match ? Number(match[1]) / 1024 : null;
    } catch {
      return null;
    }
  }
  if (process.platform === "win32") {
    const out = Bun.spawnSync(["powershell", "-NoProfile", "-Command", `(Get-Process -Id ${pid}).WorkingSet64`]);
    const bytes = Number(out.stdout.toString().trim());
    return Number.isFinite(bytes) && bytes > 0 ? bytes / (1024 * 1024) : null;
  }
  return null;
}

async function waitForHealth(baseUrl: string, timeoutMs = 10_000): Promise<{ elapsedMs: number; json: Record<string, unknown> }> {
  const start = performance.now();
  while (performance.now() - start < timeoutMs) {
    try {
      const res = await fetch(`${baseUrl}/health`);
      if (res.status === 200) {
        const elapsedMs = Math.round((performance.now() - start) * 10) / 10;
        const json = (await res.json()) as Record<string, unknown>;
        return { elapsedMs, json };
      }
    } catch {
      // Server still starting
    }
    await Bun.sleep(5);
  }
  throw new Error(`Timed out waiting for ${baseUrl}/health after ${timeoutMs}ms`);
}

function assert(cond: unknown, msg: string): asserts cond {
  if (!cond) throw new Error(`Smoke assertion failed: ${msg}`);
}

async function signIn(baseUrl: string, loginCode: string, pin: string, passLabel: string): Promise<string> {
  const res = await fetch(`${baseUrl}/api/v1/auth/sign-in`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ login_code: loginCode, pin }),
  });
  const bodyText = await res.text();
  assert(res.status === 200, `${passLabel} sign-in status=${res.status} body=${bodyText}`);

  let parsed: { data?: { token?: string } };
  try {
    parsed = JSON.parse(bodyText) as { data?: { token?: string } };
  } catch {
    throw new Error(`Smoke assertion failed: ${passLabel} sign-in returned non-JSON: ${bodyText}`);
  }
  const token = parsed?.data?.token;
  assert(typeof token === "string" && token.length > 0, `${passLabel} sign-in returned no data.token: ${bodyText}`);
  return token;
}

function spawnProdServer(binary: string, port: number, dbUrl: string, mediaDir: string, staffLanUrl: string) {
  return Bun.spawn([binary], {
    env: {
      ...process.env,
      APP_ENV: "production",
      BIND_HOST: "127.0.0.1",
      PORT: String(port),
      DATABASE_URL: dbUrl,
      MEDIA_DIR: mediaDir,
      STAFF_LAN_URL: staffLanUrl,
      CORS_ALLOWED_ORIGINS: "",
    },
    stdout: "pipe",
    stderr: "pipe",
  });
}

async function readStreamSafe(stream: ReadableStream<Uint8Array> | null): Promise<string> {
  if (!stream) return "";
  try {
    return await new Response(stream).text();
  } catch {
    return "";
  }
}

async function main() {
  const { binary, expectedVersion, strictBudget } = parseArgs(process.argv.slice(2));
  const dbUrl =
    process.env.SMOKE_DATABASE_URL ??
    process.env.TEST_DATABASE_URL ??
    "postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_test?sslmode=disable";

  // 1. CLI --version check
  const verRun = Bun.spawnSync([binary, "--version"]);
  assert(
    verRun.exitCode === 0,
    `--version exited with ${verRun.exitCode}: stderr=${verRun.stderr.toString().trim()}`,
  );
  const verOut = verRun.stdout.toString().trim();
  assert(verOut.includes(expectedVersion), `--version output "${verOut}" missing "${expectedVersion}"`);
  console.log(`✓ --version: ${verOut}`);

  // 2. Production hardening refusal checks
  const noDbRun = Bun.spawnSync([binary], {
    env: { ...process.env, APP_ENV: "production", DATABASE_URL: "", BIND_HOST: "127.0.0.1" },
  });
  assert(
    noDbRun.exitCode !== 0,
    `expected non-zero exit when DATABASE_URL missing in production (stdout=${noDbRun.stdout.toString().trim()}, stderr=${noDbRun.stderr.toString().trim()})`,
  );

  const wildcardCorsRun = Bun.spawnSync([binary], {
    env: { ...process.env, APP_ENV: "production", DATABASE_URL: dbUrl, CORS_ALLOWED_ORIGINS: "*", BIND_HOST: "127.0.0.1" },
  });
  assert(
    wildcardCorsRun.exitCode !== 0,
    `expected non-zero exit when CORS_ALLOWED_ORIGINS=* in production (stdout=${wildcardCorsRun.stdout.toString().trim()}, stderr=${wildcardCorsRun.stderr.toString().trim()})`,
  );
  console.log("✓ Production config guards enforced");

  const mediaDir = mkdtempSync(join(tmpdir(), "open-pos-smoke-"));
  const staffLanUrl = "http://192.168.1.50:8080";
  const loginCode = "SMOKE01";
  const pin = "246810";

  try {
    // 3. Pass 1: boot in production, verify routes, auth, local-access, and graceful shutdown
    const port1 = await getFreePort();
    const base1 = `http://127.0.0.1:${port1}`;
    const proc1 = spawnProdServer(binary, port1, dbUrl, mediaDir, staffLanUrl);

    let pass1Passed = false;
    let pass1Err: unknown = null;
    try {
      const h1 = await waitForHealth(base1);
      assert(h1.json.status === "healthy", `health status=${String(h1.json.status)} body=${JSON.stringify(h1.json)}`);
      assert(h1.json.database === "up", `health database=${String(h1.json.database)} body=${JSON.stringify(h1.json)}`);
      assert(
        h1.json.version === expectedVersion,
        `health version=${String(h1.json.version)} want=${expectedVersion} body=${JSON.stringify(h1.json)}`,
      );
      assert(!JSON.stringify(h1.json).includes("cafe_pos_dev"), "health leaked credentials");

      // Disabled routes in production
      const swg = await fetch(`${base1}/swagger/index.html`);
      assert(swg.status === 404, `expected /swagger/index.html 404 in prod, got ${swg.status} body=${await swg.text()}`);
      const desk = await fetch(`${base1}/_desktop/config`);
      assert(desk.status === 404, `expected /_desktop/config 404 on server, got ${desk.status} body=${await desk.text()}`);

      // Embedded SPAs & SPA fallback
      for (const route of ["/", "/tables", "/guest/"]) {
        const r = await fetch(`${base1}${route}`);
        assert(r.status === 200, `expected 200 for ${route}, got ${r.status} body=${await r.text()}`);
        assert((r.headers.get("content-type") ?? "").includes("text/html"), `expected HTML for ${route}`);
      }

      // Anonymous access rejected
      const anon = await fetch(`${base1}/api/v1/tables/overview`);
      assert(
        anon.status === 401,
        `expected 401 for anonymous /api/v1/tables/overview, got ${anon.status} body=${await anon.text()}`,
      );

      // Bootstrap manager (may already exist if run on non-fresh DB) + sign in
      const boot = await fetch(`${base1}/api/v1/auth/bootstrap`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ display_name: "Smoke Manager", login_code: loginCode, pin }),
      });
      if (boot.status !== 201 && boot.status !== 409) {
        throw new Error(`Smoke assertion failed: bootstrap status=${boot.status} body=${await boot.text()}`);
      }

      const token = await signIn(base1, loginCode, pin, "Pass 1");
      const authHeaders = { Authorization: `Bearer ${token}` };

      const tables = await fetch(`${base1}/api/v1/tables/overview`, { headers: authHeaders });
      assert(
        tables.status === 200,
        `authenticated /api/v1/tables/overview status=${tables.status} body=${await tables.text()}`,
      );

      const localAccess = await fetch(`${base1}/api/v1/system/local-access`, { headers: authHeaders });
      const laBody = await localAccess.text();
      assert(localAccess.status === 200, `/api/v1/system/local-access status=${localAccess.status} body=${laBody}`);
      const laJson = JSON.parse(laBody) as { configured: boolean; url: string };
      assert(laJson.configured === true && laJson.url === staffLanUrl, `unexpected local-access: ${laBody}`);
      console.log("✓ Production routes, SPA embedding, auth, and Local Access QR verified");
      pass1Passed = true;
    } catch (err) {
      pass1Err = err;
    } finally {
      proc1.kill("SIGTERM");
      const code1 = await proc1.exited;
      if (!pass1Passed) {
        const stderr = await readStreamSafe(proc1.stderr);
        const stdout = await readStreamSafe(proc1.stdout);
        const msg = pass1Err instanceof Error ? pass1Err.message : String(pass1Err);
        throw new Error(`${msg}\n[Pass 1 stdout]: ${stdout.trim()}\n[Pass 1 stderr]: ${stderr.trim()}`);
      }
      if (process.platform !== "win32") {
        assert(code1 === 0, `Pass 1 graceful shutdown exited with ${code1}`);
      }
    }

    // 4. Pass 2: warm-migrated DB cold start & RSS measurement
    const port2 = await getFreePort();
    const base2 = `http://127.0.0.1:${port2}`;
    const proc2 = spawnProdServer(binary, port2, dbUrl, mediaDir, staffLanUrl);

    let pass2Passed = false;
    let pass2Err: unknown = null;
    try {
      const h2 = await waitForHealth(base2);
      const token2 = await signIn(base2, loginCode, pin, "Pass 2");
      const tables2 = await fetch(`${base2}/api/v1/tables/overview`, {
        headers: { Authorization: `Bearer ${token2}` },
      });
      assert(
        tables2.status === 200,
        `Pass 2 protected read /api/v1/tables/overview status=${tables2.status} body=${await tables2.text()}`,
      );

      const rssMiB = readRssMiB(proc2.pid);
      const maxStartMs = strictBudget ? 50 : 500;
      const maxRssMiB = 30;
      console.log(
        `✓ Metrics: cold_start_ms=${h2.elapsedMs} (limit ${maxStartMs}ms), rss_mib=${rssMiB?.toFixed(2) ?? "n/a"} (limit ${maxRssMiB} MiB)`,
      );
      assert(h2.elapsedMs <= maxStartMs, `cold_start_ms ${h2.elapsedMs} exceeded limit ${maxStartMs}ms`);
      if (rssMiB !== null) {
        assert(rssMiB <= maxRssMiB, `rss_mib ${rssMiB.toFixed(2)} exceeded limit ${maxRssMiB} MiB`);
      }
      pass2Passed = true;
    } catch (err) {
      pass2Err = err;
    } finally {
      proc2.kill("SIGTERM");
      await proc2.exited;
      if (!pass2Passed) {
        const stderr = await readStreamSafe(proc2.stderr);
        const stdout = await readStreamSafe(proc2.stdout);
        const msg = pass2Err instanceof Error ? pass2Err.message : String(pass2Err);
        throw new Error(`${msg}\n[Pass 2 stdout]: ${stdout.trim()}\n[Pass 2 stderr]: ${stderr.trim()}`);
      }
    }
  } finally {
    rmSync(mediaDir, { recursive: true, force: true });
  }
}

await main();
