import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { join } from "node:path";
import test from "node:test";
import { commands, root, runSteps, stepsFor } from "./workspace.mjs";

/** @type {import("./workspace.mjs").Tools} */
const selected = {
  go: "go",
  gofmt: "gofmt",
  pulumi: "pulumi",
  nodeTool: (name, bin) => join("installed tools", name, bin),
  requirePath() {},
};

test("every public command produces argument-array steps", () => {
  for (const command of commands) {
    const steps = stepsFor(command, selected);
    assert.ok(steps.length > 0, command);
    for (const step of steps) {
      assert.equal(typeof step.command, "string");
      assert.ok(Array.isArray(step.args));
      assert.ok(step.cwd.startsWith(root));
    }
  }
});

test("SDK generation uses the module-pinned Node.js-only Go generator", () => {
  const steps = stepsFor("generate", selected);
  assert.ok(steps.some((step) => step.args.join(" ") === "run ./tools/sdk"));
  assert.match(steps.at(-1)?.args[0] ?? "", /support-matrix\.mjs$/);
  assert.deepEqual(stepsFor("generate:sdk:check", selected)[0]?.args, [
    "run",
    "./tools/sdk",
    "-check",
  ]);
});

test("missing generation artifacts are errors, not successful no-ops", () => {
  assert.throws(
    () =>
      stepsFor("generate", {
        ...selected,
        requirePath(path) {
          throw new Error(`missing ${path}`);
        },
      }),
    /pulumi-gen-convex/,
  );
});

test("unknown commands fail before running a child", () => {
  assert.throws(() => stepsFor("publish", selected), /Unknown command/);
});

test("API checks never select refresh or in-place generation", () => {
  assert.deepEqual(stepsFor("generate:api:check", selected)[0]?.args, [
    "run",
    "./tools/contract",
    "-check-generated",
  ]);
  assert.deepEqual(stepsFor("contract:check", selected)[0]?.args, [
    "run",
    "./tools/contract",
  ]);
  assert.deepEqual(stepsFor("generate:api", selected)[0]?.args, [
    "generate",
    ".",
  ]);
  assert.equal(
    stepsFor("contract:refresh", selected)[0]?.args.includes("-refresh"),
    true,
  );
});

test("query generation and accounting checks are read-only when requested", () => {
  assert.deepEqual(stepsFor("generate:queries:check", selected)[0]?.args, [
    "run",
    "./tools/queries",
    "-check",
  ]);
  assert.deepEqual(stepsFor("contract:check", selected)[1]?.args, [
    "run",
    "./tools/queries",
    "-check",
  ]);
  assert.ok(
    stepsFor("generate", selected).some(
      (step) => step.args.join(" ") === "run ./tools/queries",
    ),
  );
});

test("process invocation preserves spaces without a shell", () => {
  /** @type {Array<{ command: string, args: string[],
   * options: import("node:child_process").SpawnSyncOptionsWithStringEncoding }>} */
  const calls = [];
  /** @type {import("./workspace.mjs").Spawner} */
  const spawn = (command, args, options) => {
    calls.push({ command, args, options });
    return { status: 0, stdout: "" };
  };
  runSteps(
    [{ command: "path with spaces/node", args: ["one value"], cwd: root }],
    spawn,
  );
  assert.equal(calls[0]?.options.shell, false);
  assert.deepEqual(calls[0]?.args, ["one value"]);
});

test("nonzero exit, spawn errors, and gofmt output fail", () => {
  const step = { command: "fake", args: [], cwd: root };
  assert.throws(() => runSteps([step], () => ({ status: 2 })), /failed/);
  assert.throws(
    () =>
      runSteps([step], () => ({
        status: null,
        error: new Error("not installed"),
      })),
    /not installed/,
  );
  assert.throws(
    () =>
      runSteps([{ ...step, requireEmptyOutput: true }], () => ({
        status: 0,
        stdout: "unformatted.go\n",
      })),
    /Unformatted Go files/,
  );
});

test("entrypoint help works with the installed Node runtime", () => {
  const result = spawnSync(
    process.execPath,
    [join(root, "scripts", "run.mjs"), "--help"],
    { encoding: "utf8" },
  );
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /generate:check/);
  assert.match(result.stdout, /pack:check/);
});

test("live acceptance is explicitly reported as not run by default", () => {
  const result = spawnSync(
    process.execPath,
    [join(root, "scripts", "run.mjs"), "test:acceptance"],
    { encoding: "utf8", env: { ...process.env, CONVEX_ACCEPTANCE: "" } },
  );
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /NOT RUN/);
});

test("acceptance dry-run does not execute live cases even with the outer opt-in", () => {
  const result = spawnSync(
    process.execPath,
    [join(root, "scripts", "run.mjs"), "test:acceptance"],
    {
      encoding: "utf8",
      env: {
        ...process.env,
        CONVEX_ACCEPTANCE: "1",
        CONVEX_ACCEPTANCE_DRY_RUN: "1",
      },
    },
  );
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /NOT RUN: acceptance dry-run/);
});
