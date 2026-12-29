import { spawnSync } from "node:child_process";
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { root, tools } from "./workspace.mjs";

export const liveScopes = {
  ordinary: {
    pattern:
      "^(TestProjectAcceptance|TestDeploymentAcceptance|TestDefaultEnvironmentVariableAcceptance)$",
    flags: {},
  },
  credentials: {
    pattern: "^TestCredentialAcceptance$",
    flags: {
      CONVEX_ACCEPTANCE_PRIVILEGED: "1",
      CONVEX_ACCEPTANCE_CREDENTIALS: "1",
    },
  },
  roles: {
    pattern: "^TestCustomRoleAcceptance$",
    flags: { CONVEX_ACCEPTANCE_PRIVILEGED: "1", CONVEX_ACCEPTANCE_ROLES: "1" },
  },
  operations: {
    pattern: "^TestOperation",
    flags: {
      CONVEX_ACCEPTANCE_PRIVILEGED: "1",
      CONVEX_ACCEPTANCE_OPERATIONS: "1",
    },
  },
  domains: {
    pattern: "^TestCustomDomainAcceptance$",
    flags: { CONVEX_ACCEPTANCE_DOMAINS: "1" },
  },
  code: {
    pattern: "^TestCodeDeploymentAcceptance$",
    flags: {
      CONVEX_ACCEPTANCE_PRIVILEGED: "1",
      CONVEX_ACCEPTANCE_CREDENTIALS: "1",
      CONVEX_ACCEPTANCE_CODE: "1",
    },
  },
  "code-dry-run": {
    pattern: "^TestCodeDeploymentAcceptance$",
    flags: {
      CONVEX_ACCEPTANCE_PRIVILEGED: "1",
      CONVEX_ACCEPTANCE_CREDENTIALS: "1",
      CONVEX_ACCEPTANCE_CODE: "1",
      CONVEX_ACCEPTANCE_CODE_DRY_RUN: "1",
    },
  },
  restricted: { pattern: "", flags: {} },
};

/** @param {string} output @param {number | null} exitCode */
export function summarizeAcceptance(output, exitCode) {
  /** @type {Map<string, string>} */
  const tests = new Map();
  for (const line of output.trim().split(/\r?\n/)) {
    if (!line) continue;
    const event = JSON.parse(line);
    if (event.Test && ["pass", "fail", "skip"].includes(event.Action)) {
      tests.set(`${event.Package}:${event.Test}`, event.Action);
    }
  }
  if (!tests.size)
    throw new Error(
      "No tagged acceptance cases were reported; this is not a passing live subset",
    );
  const counts = { passed: 0, failed: 0, skipped: 0 };
  for (const state of tests.values()) {
    if (state === "pass") counts.passed++;
    if (state === "fail") counts.failed++;
    if (state === "skip") counts.skipped++;
  }
  return {
    status:
      exitCode !== 0 || counts.failed
        ? "failed"
        : counts.passed === 0
          ? "not-run"
          : counts.skipped
            ? "passed-with-skips"
            : "passed-subset",
    ...counts,
    cases: [...tests].map(([name, result]) => ({ name, result })),
    comprehensiveLivePass: false,
  };
}

if (
  process.argv[1] &&
  resolve(process.argv[1]) === fileURLToPath(import.meta.url)
) {
  const scope = process.env.CONVEX_ACCEPTANCE_SCOPE ?? "ordinary";
  if (!Object.hasOwn(liveScopes, scope))
    throw new Error("Unknown explicitly selected acceptance scope");
  const selected = liveScopes[/** @type {keyof typeof liveScopes} */ (scope)];
  const enabled =
    process.env.CONVEX_ACCEPTANCE === "1" &&
    process.env.CONVEX_ACCEPTANCE_DRY_RUN !== "1";
  const version = JSON.parse(
    readFileSync(join(root, "sdk/nodejs/package.json"), "utf8"),
  ).version;
  let summary;
  if (scope === "restricted") {
    summary = {
      status: "not-run",
      passed: 0,
      failed: 0,
      skipped: 1,
      cases: [],
      comprehensiveLivePass: false,
      reason:
        "Restricted team creation is unconditionally guarded; official integration authorization remains unverified.",
    };
  } else {
    const arguments_ = [
      "test",
      "-json",
      "-count=1",
      "-timeout=60m",
      "-tags=acceptance",
      "./tests/acceptance/...",
    ];
    if (enabled) arguments_.push("-run", selected.pattern);
    const environment = { ...process.env };
    // A chosen subset cannot inherit opt-ins for a broader privilege family.
    for (const key of [
      "CONVEX_ACCEPTANCE_PRIVILEGED",
      "CONVEX_ACCEPTANCE_CREDENTIALS",
      "CONVEX_ACCEPTANCE_ROLES",
      "CONVEX_ACCEPTANCE_OPERATIONS",
      "CONVEX_ACCEPTANCE_DOMAINS",
      "CONVEX_ACCEPTANCE_CODE",
      "CONVEX_ACCEPTANCE_CODE_DRY_RUN",
      "CONVEX_ACCEPTANCE_RESTRICTED",
    ]) {
      environment[key] = "";
    }
    if (enabled) Object.assign(environment, selected.flags);
    const result = spawnSync(tools().go, arguments_, {
      cwd: join(root, "provider"),
      env: environment,
      shell: false,
      encoding: "utf8",
      maxBuffer: 32 << 20,
      timeout: 3_660_000,
    });
    // Raw output can contain sensitive backend observations if a future test is
    // defective. Do not persist or forward it: record only Go test identities.
    summary = summarizeAcceptance(
      result.stdout ?? "",
      result.error ? null : result.status,
    );
    if (result.error || result.status !== 0) process.exitCode = 1;
  }
  const output = join(root, "coverage", "acceptance");
  mkdirSync(output, { recursive: true });
  writeFileSync(
    join(output, "report.json"),
    JSON.stringify(
      {
        version,
        scope,
        enabled,
        generatedAt: new Date().toISOString(),
        cliVersion: "1.52.0",
        fixtureCompatibility: "separately-required",
        ...summary,
      },
      null,
      2,
    ) + "\n",
  );
  console.log(
    `Acceptance ${scope}: ${summary.status.toUpperCase()}; ${summary.passed} passed, ${summary.failed} failed, ${summary.skipped} skipped. No comprehensive live pass claimed.`,
  );
}
