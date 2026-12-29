import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { checkSDKCoverage } from "./sdk-coverage.mjs";

test("SDK overlay gate reports non-applicability or enforces every 95% metric/file", () => {
  const root = mkdtempSync(join(tmpdir(), "convex-sdk-coverage-"));
  try {
    assert.match(checkSDKCoverage(root), /NOT APPLICABLE/);
    const overlay = join(root, "sdk/nodejs/overlays");
    const reports = join(root, "coverage/sdk");
    mkdirSync(overlay, { recursive: true });
    mkdirSync(reports, { recursive: true });
    const file = join(overlay, "helper.ts");
    writeFileSync(file, "export const helper = 1;\n");
    const report = join(reports, "coverage-summary.json");
    writeFileSync(report, "{}");
    assert.throws(() => checkSDKCoverage(root), /missing coverage/);
    const summary = Object.fromEntries(
      ["lines", "statements", "functions", "branches"].map((metric) => [
        metric,
        { pct: 95 },
      ]),
    );
    writeFileSync(report, JSON.stringify({ [file]: summary }));
    assert.match(checkSDKCoverage(root), /meet all 95%/);
    for (const metric of ["lines", "statements", "functions", "branches"]) {
      writeFileSync(
        report,
        JSON.stringify({
          [file]: { ...summary, [metric]: { pct: 94.99 } },
        }),
      );
      assert.throws(() => checkSDKCoverage(root), /below 95%/);
    }
    mkdirSync(join(overlay, "nested"));
    writeFileSync(join(overlay, "nested/helper.test.ts"), "export {};");
    writeFileSync(join(overlay, "nested/helper.d.ts"), "export {};");
    writeFileSync(
      report,
      JSON.stringify({ [file.replaceAll("\\", "/")]: summary }),
    );
    assert.match(checkSDKCoverage(root), /meet all 95%/);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});
