import { mkdirSync, readFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { root, runSteps, tools } from "./workspace.mjs";

/** @param {string} text */
export function summarizeGoCoverage(text) {
  /** @type {Map<string, {statements: number, covered: number}>} */
  const blocks = new Map();
  const lines = text.trim().split(/\r?\n/);
  if (!/^mode: (?:set|count|atomic)$/.test(lines.shift() ?? "")) {
    throw new Error("Invalid Go coverage profile");
  }
  for (const line of lines) {
    const match = /^(.+):(\d+\.\d+,\d+\.\d+) (\d+) (\d+)$/.exec(line);
    if (!match) throw new Error("Malformed Go coverage block");
    const [, file = "", span = "", size = "", hits = ""] = match;
    // Generated HTTP client and explicitly test-only fixture implementations.
    if (/\/internal\/(?:api|testutil)\//.test(file)) continue;
    const key = `${file}:${span}`;
    const count = Number(size);
    const prior = blocks.get(key);
    if (prior && prior.statements !== count)
      throw new Error("Inconsistent coverage block");
    blocks.set(key, {
      statements: count,
      covered: (prior?.covered ?? 0) || (Number(hits) > 0 ? count : 0),
    });
  }
  let total = 0;
  let covered = 0;
  for (const block of blocks.values()) {
    total += block.statements;
    covered += block.covered;
  }
  if (!total) throw new Error("Go handwritten coverage cannot pass vacuously");
  return { total, covered, percent: (covered / total) * 100 };
}

/** @param {string} text @param {number} [threshold] */
export function enforceGoCoverage(text, threshold = 90) {
  const result = summarizeGoCoverage(text);
  if (result.percent < threshold) {
    throw new Error(
      `Go handwritten statement coverage ${result.percent.toFixed(2)}% is below ${threshold}% (${result.covered}/${result.total}); release gate FAILED.`,
    );
  }
  return result;
}

if (
  process.argv[1] &&
  resolve(process.argv[1]) === fileURLToPath(import.meta.url)
) {
  const profile = join(root, "coverage", "go.out");
  mkdirSync(join(root, "coverage"), { recursive: true });
  const selected = tools();
  runSteps([
    {
      command: selected.go,
      cwd: join(root, "provider"),
      args: [
        "test",
        "-count=1",
        "-coverpkg=./...",
        `-coverprofile=${profile}`,
        "./...",
      ],
    },
  ]);
  const result = enforceGoCoverage(readFileSync(profile, "utf8"));
  console.log(
    `Go handwritten statement coverage PASS: ${result.percent.toFixed(2)}% (${result.covered}/${result.total}).`,
  );
}
