import assert from "node:assert/strict";
import test from "node:test";
import { enforceGoCoverage, summarizeGoCoverage } from "./go-coverage.mjs";

test("Go coverage merges blocks, excludes only generated/fixtures and rejects empty/missing coverage", () => {
  const header = "mode: atomic\n";
  const text =
    header +
    "module/internal/resources/a.go:1.1,2.1 9 0\n" +
    "module/internal/resources/a.go:1.1,2.1 9 1\n" +
    "module/internal/resources/b.go:1.1,2.1 1 0\n" +
    "module/internal/api/generated.go:1.1,2.1 100 0\n" +
    "module/internal/testutil/fixture.go:1.1,2.1 100 0\n";
  assert.deepEqual(enforceGoCoverage(text), {
    total: 10,
    covered: 9,
    percent: 90,
  });
  assert.throws(
    () => enforceGoCoverage(text.replace("9 1", "9 0")),
    /below 90%/,
  );
  assert.throws(() => summarizeGoCoverage(header), /vacuously/);
  assert.throws(() => summarizeGoCoverage("bad header"), /Invalid/);
  assert.throws(() => summarizeGoCoverage(header + "bad block"), /Malformed/);
  assert.throws(
    () =>
      summarizeGoCoverage(
        text + "module/internal/resources/a.go:1.1,2.1 5 0\n",
      ),
    /Inconsistent/,
  );
});
