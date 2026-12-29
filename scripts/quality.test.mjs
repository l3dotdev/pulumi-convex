import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { root, tools } from "./workspace.mjs";

/** @param {import("node:test").TestContext} context */
function fixture(context) {
  const path = mkdtempSync(join(tmpdir(), "pulumi-convex-quality-"));
  context.after(() => rmSync(path, { recursive: true, force: true }));
  return path;
}

/** @param {string} tool @param {string} bin @param {string[]} args */
function runTool(tool, bin, args) {
  return spawnSync(process.execPath, [tools().nodeTool(tool, bin), ...args], {
    cwd: root,
    encoding: "utf8",
    shell: false,
  });
}

test("Oxlint rejects explicit any and debugger in handwritten TypeScript", (t) => {
  const file = join(fixture(t), "bad.ts");
  writeFileSync(file, "const value: any = 1; debugger; console.log(value);\n");
  const result = runTool("oxlint", "oxlint", [
    "--config",
    join(root, ".oxlintrc.json"),
    "--deny-warnings",
    "--no-ignore",
    file,
  ]);
  assert.equal(result.error, undefined);
  assert.notEqual(result.status, 0);
  assert.match(result.stdout + result.stderr, /no-explicit-any/);
  assert.match(result.stdout + result.stderr, /no-debugger/);
});

test("strict TypeScript rejects incorrect assignments", (t) => {
  const directory = fixture(t);
  writeFileSync(
    join(directory, "bad.ts"),
    'const count: number = "incorrect"; export { count };\n',
  );
  const config = join(directory, "tsconfig.json");
  writeFileSync(
    config,
    JSON.stringify({
      extends: join(root, "tsconfig.json"),
      compilerOptions: { types: [] },
      include: ["bad.ts"],
      exclude: [],
    }),
  );
  const result = runTool("typescript", "tsc", ["-p", config]);
  assert.equal(result.error, undefined);
  assert.notEqual(result.status, 0);
  assert.match(result.stdout + result.stderr, /TS2322/);
});

test("Prettier rejects unformatted JavaScript", (t) => {
  const file = join(fixture(t), "bad.mjs");
  writeFileSync(file, "export const answer={ok:true}\n");
  const result = runTool("prettier", "prettier", [
    "--config",
    join(root, ".prettierrc.json"),
    "--check",
    file,
  ]);
  assert.equal(result.error, undefined);
  assert.equal(result.status, 1);
  assert.match(result.stdout + result.stderr, /Code style issues/);
});

test("gofmt detects noncanonical Go formatting", (t) => {
  const file = join(fixture(t), "bad.go");
  writeFileSync(file, "package fixture\nfunc Example( ) { }\n");
  const result = spawnSync(tools().gofmt, ["-l", file], { encoding: "utf8" });
  assert.equal(result.error, undefined);
  assert.equal(result.status, 0);
  assert.ok(result.stdout.trim().endsWith("bad.go"));
});
