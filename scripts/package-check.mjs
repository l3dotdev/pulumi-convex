import { spawnSync } from "node:child_process";
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { basename, dirname, join } from "node:path";
import { consumerLock } from "./consumer-lock.mjs";
import { validatePackedSDK } from "./package-policy.mjs";
import { root, runSteps, stepsFor } from "./workspace.mjs";

// Invoke the already-installed pnpm JS entrypoint, not a shell or download shim.
const pnpm = process.env.npm_execpath;
if (!pnpm || !existsSync(pnpm) || !/pnpm\.(?:c?js|mjs)$/.test(pnpm)) {
  throw new Error(
    "Run pnpm pack:check with the pinned installed pnpm; no implicit package-manager download.",
  );
}
/** @param {string} command @param {string[]} args @param {string} cwd */
function run(command, args, cwd) {
  const result = spawnSync(command, args, {
    cwd,
    encoding: "utf8",
    shell: false,
    timeout: 180_000,
    env: {
      ...process.env,
      CI: "1",
      COREPACK_ENABLE_NETWORK: "0",
      PULUMI_SKIP_UPDATE_CHECK: "true",
      PULUMI_DISABLE_AUTOMATIC_PLUGIN_ACQUISITION: "true",
      CONVEX_ACCESS_TOKEN: "",
      CONVEX_DEPLOY_KEY: "",
    },
  });
  if (result.error || result.status !== 0) {
    throw new Error(
      `Isolated package check failed: ${command}\n${result.stderr || result.stdout || "process could not complete"}`,
    );
  }
  return result.stdout;
}

runSteps(stepsFor("build").slice(1)); // SDK compilation only; no plugin installation.
const base =
  process.platform === "win32"
    ? join(process.env.LOCALAPPDATA ?? tmpdir(), "Temp", "opencode")
    : tmpdir();
mkdirSync(base, { recursive: true });
const temporary = mkdtempSync(
  join(base, "convex packed consumer with spaces-"),
);
try {
  // pnpm selects a drive-local store on Windows. Reuse the already populated
  // repository store explicitly when the external consumer lives on C:.
  const store = run(process.execPath, [pnpm, "store", "path"], root).trim();
  run(
    process.execPath,
    [pnpm, "pack", "--pack-destination", temporary],
    join(root, "sdk/nodejs"),
  );
  const archives = readdirSync(temporary).filter((file) =>
    file.endsWith(".tgz"),
  );
  if (archives.length !== 1)
    throw new Error("Expected exactly one packed public SDK");
  const archive = join(temporary, archives[0] ?? "");
  const tar =
    process.platform === "win32"
      ? join(process.env.SystemRoot ?? "C:\\Windows", "System32", "tar.exe")
      : "tar";
  const files = run(tar, ["-tzf", archive], temporary)
    .trim()
    .split(/\r?\n/)
    .filter((file) => !file.endsWith("/"));
  const manifest = JSON.parse(
    run(tar, ["-xOzf", archive, "package/package.json"], temporary),
  );
  validatePackedSDK(manifest, files);
  const license = run(tar, ["-xOzf", archive, "package/LICENSE"], temporary);
  if (license !== readFileSync(join(root, "LICENSE"), "utf8")) {
    throw new Error("Packed SDK license differs from the repository license");
  }
  const consumer = consumerLock(
    readFileSync(join(root, "pnpm-lock.yaml"), "utf8"),
    basename(archive),
    readFileSync(archive),
    manifest,
  );
  writeFileSync(
    join(temporary, "package.json"),
    JSON.stringify(consumer.manifest),
  );
  writeFileSync(join(temporary, "pnpm-lock.yaml"), consumer.lockfile);
  run(
    process.execPath,
    [
      pnpm,
      "install",
      "--offline",
      "--ignore-scripts",
      "--frozen-lockfile",
      "--cache-dir",
      join(temporary, "empty-metadata-cache"),
      "--store-dir",
      dirname(store),
    ],
    temporary,
  );
  const installed = join(temporary, "node_modules", "@l3dev", "pulumi-convex");
  if (
    existsSync(join(installed, "node_modules", "convex")) ||
    existsSync(join(temporary, "node_modules", "convex"))
  ) {
    throw new Error("Packed consumer implicitly installed an application CLI");
  }
  const installedManifest = JSON.parse(
    readFileSync(join(installed, "package.json"), "utf8"),
  );
  if (installedManifest.version !== manifest.version)
    throw new Error("Installed packed version differs");
  writeFileSync(
    join(temporary, "runtime.cjs"),
    `
const assert = require("node:assert/strict");
const sdk = require("@l3dev/pulumi-convex");
for (const name of ["Provider", "Project", "Deployment", "DeployKey", "CodeDeployment", "getProject", "getProjectOutput"]) {
  assert.equal(typeof sdk[name], "function", name);
}
assert.equal(typeof sdk.operations.TeamInvitation, "function");
assert.equal(sdk.DeploymentType.Development, "dev");
assert.equal(require("@l3dev/pulumi-convex/bin/utilities").getVersion(), "${manifest.version}");
assert.equal(require("@l3dev/pulumi-convex/bin/utilities").resourceOptsDefaults().pluginDownloadURL, ${JSON.stringify(manifest.pulumi.server)});
`,
  );
  run(process.execPath, ["runtime.cjs"], temporary);
  writeFileSync(
    join(temporary, "consumer.ts"),
    `
import * as pulumi from "@pulumi/pulumi";
import * as convex from "@l3dev/pulumi-convex";
export const args: convex.CodeDeploymentArgs = {
  deploymentName: pulumi.output("cloud"), deployKey: pulumi.secret("prod:cloud|type-fixture"),
  workingDirectory: "./installed-app", dryRunOnPreview: true,
  typecheck: convex.TypecheckMode.Enable, sources: { includes: ["convex/**"] },
};
export const project: convex.ProjectArgs = { name: "Packed" };
export const query: typeof convex.getProjectOutput = convex.getProjectOutput;
export const receipt: convex.operations.TeamInvitationArgs = {
  executionKey: "reviewed", email: pulumi.secret("fixture@example.test"),
  role: convex.operations.InvitationRole.Developer,
};
`,
  );
  run(
    process.execPath,
    [
      join(temporary, "node_modules", "typescript", "bin", "tsc"),
      "--strict",
      "--noEmit",
      "--skipLibCheck",
      "--target",
      "ES2022",
      "--module",
      "NodeNext",
      "--moduleResolution",
      "NodeNext",
      "consumer.ts",
    ],
    temporary,
  );
  if (process.argv.includes("--plugin-fixture")) {
    const evidence = run(
      process.execPath,
      [join(root, "scripts/plugin-fixture-check.mjs"), "--consumer", temporary],
      temporary,
    );
    console.log(evidence.trim());
  }
  console.log(
    `Packed ${manifest.name}@${manifest.version}: ${files.length} files, isolated offline pnpm runtime/declarations/plugin metadata PASS; ${process.argv.includes("--plugin-fixture") ? "uncached packed-SDK fixture acquisition PASS; real GitHub/live execution NOT RUN" : "real-host acquisition/live execution NOT RUN"}.`,
  );
} finally {
  rmSync(temporary, { recursive: true, force: true });
}
