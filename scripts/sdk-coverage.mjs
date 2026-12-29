import { existsSync, readFileSync, readdirSync } from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { root } from "./workspace.mjs";

/** @param {string} path @returns {string[]} */
function sources(path) {
  if (!existsSync(path)) return [];
  return readdirSync(path, { withFileTypes: true }).flatMap((entry) => {
    const file = join(path, entry.name);
    if (entry.isDirectory()) return sources(file);
    return entry.isFile() &&
      file.endsWith(".ts") &&
      !file.endsWith(".d.ts") &&
      !file.endsWith(".test.ts")
      ? [file]
      : [];
  });
}

/** @param {string} base @returns {string} */
export function checkSDKCoverage(base) {
  const files = sources(join(base, "sdk/nodejs/overlays"));
  if (files.length === 0) {
    return "SDK handwritten runtime coverage: NOT APPLICABLE (no production overlays; generated bindings excluded). Consumer behavior tests still ran.";
  }
  const summary = JSON.parse(
    readFileSync(join(base, "coverage/sdk/coverage-summary.json"), "utf8"),
  );
  for (const file of files) {
    const entry = summary[file] ?? summary[file.replaceAll("\\", "/")];
    if (!entry) throw new Error("SDK production overlay missing coverage");
    for (const metric of ["lines", "statements", "functions", "branches"]) {
      if (typeof entry[metric]?.pct !== "number" || entry[metric].pct < 95) {
        throw new Error(
          `SDK handwritten runtime coverage below 95% (${metric})`,
        );
      }
    }
  }
  return "SDK handwritten production overlays meet all 95% coverage gates.";
}

if (
  process.argv[1] &&
  resolve(process.argv[1]) === fileURLToPath(import.meta.url)
) {
  console.log(checkSDKCoverage(root));
}
