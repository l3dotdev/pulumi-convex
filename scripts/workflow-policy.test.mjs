import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import test from "node:test";
import { supportedTargets } from "./artifact-policy.mjs";
import { root } from "./workspace.mjs";

test("offline workflow covers all target/gate families without exposing live secrets", () => {
  const workflow = readFileSync(
    join(root, ".github/workflows/offline.yml"),
    "utf8",
  );
  for (const target of supportedTargets)
    assert.ok(workflow.includes(`target: ${target}`), target);
  for (const command of [
    "install --frozen-lockfile",
    "generate:check",
    "contract:check",
    "lint",
    "format:check",
    "typecheck",
    "test:sdk",
    "test:coverage",
    "test:race",
    "test:cli",
    "test:engine",
    "pack:check",
    "build:artifacts",
  ])
    assert.ok(workflow.includes(`pnpm ${command}`), command);
  assert.match(workflow, /CONVEX_ACCEPTANCE: "0"/);
  assert.ok(!workflow.includes("secrets."));
  assert.ok(!workflow.includes("pull_request_target"));
  assert.match(workflow, /contents: read/);
  assert.ok(workflow.includes("node scripts/install-pulumi-ci.mjs"));
  assert.ok(!workflow.includes("pulumi/setup-pulumi@"));
});
test("live workflow requires dispatch, explicit mutation acknowledgment, default branch and protected environments", () => {
  const workflow = readFileSync(
    join(root, ".github/workflows/acceptance.yml"),
    "utf8",
  );
  assert.match(workflow, /workflow_dispatch:/);
  assert.ok(!/^\s+(?:pull_request|pull_request_target|push):/m.test(workflow));
  assert.match(workflow, /if: inputs\.authorize-live-mutations && github\.ref/);
  assert.match(workflow, /github\.event\.repository\.default_branch/);
  assert.match(workflow, /environment: convex-live-/);
  assert.match(workflow, /contents: read/);
  assert.ok(!workflow.includes("id-token: write"));
  assert.ok(!workflow.includes("publish"));
  for (const source of [
    workflow,
    readFileSync(join(root, ".github/workflows/offline.yml"), "utf8"),
  ]) {
    for (const match of source.matchAll(/uses: ([^\s]+)/g))
      assert.match(match[1] ?? "", /@[a-f0-9]{40}$/);
  }
});

test("candidate workflow prepares only authorized-source SDK/native artifacts without publishing or tagging", () => {
  const workflow = readFileSync(
    join(root, ".github/workflows/candidate.yml"),
    "utf8",
  );
  assert.match(workflow, /workflow_dispatch:/);
  assert.match(workflow, /github\.repository == 'l3dotdev\/pulumi-convex'/);
  assert.match(workflow, /github\.ref == 'refs\/heads\/main'/);
  assert.ok(workflow.includes("node scripts/install-pulumi-ci.mjs"));
  assert.ok(!workflow.includes("pulumi/setup-pulumi@"));
  assert.match(workflow, /contents: read/);
  assert.ok(!/^\s+(?:push|pull_request|release):/m.test(workflow));
  assert.ok(!workflow.includes("secrets."));
  assert.ok(
    !workflow.includes("npm publish") &&
      !workflow.includes("gh release") &&
      !workflow.includes("git tag"),
  );
  assert.ok(
    workflow.includes("pnpm build:artifacts") &&
      workflow.includes("pnpm pack:candidate"),
  );
  assert.ok(
    !workflow.includes("id-token: write") &&
      !workflow.includes("attestations: write"),
  );
});
