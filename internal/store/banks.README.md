# banks.json

The VietQR bank list (NAPAS BINs) embedded into the binary, so the POS never
calls an external service at runtime (BA-2 spec §6.2).

- Source: `https://api.vietqr.io/v2/banks`, fetched 2026-12-11 (78 entries).
- Kept: `bin`, `code`, `shortName` (as `short_name`), `name`. Every entry, not
  only `transferSupported = 1`.
- `971022` is listed twice (BaoKim, ViCasso); the first in API order is kept,
  leaving 77 unique BINs. Sorted by `short_name` in byte order (uppercase before
  lowercase), which is what `TestLoadBanks` checks.

To refresh, run this from the repo root and commit the result. A bank removed
from the list makes a saved profile using it fail validation on its next save,
never on read.

```bash
curl -s https://api.vietqr.io/v2/banks | node -e '
let s = "";
process.stdin.on("data", (d) => (s += d)).on("end", () => {
  const seen = new Set();
  const banks = [];
  for (const x of JSON.parse(s).data) {
    if (seen.has(x.bin)) continue; // 971022 is listed twice; keep the first
    seen.add(x.bin);
    banks.push({ bin: x.bin, code: x.code, short_name: x.shortName, name: x.name });
  }
  banks.sort((a, b) => (a.short_name < b.short_name ? -1 : a.short_name > b.short_name ? 1 : 0));
  process.stdout.write(JSON.stringify(banks, null, 2) + "\n");
});' > internal/store/banks.json
```
