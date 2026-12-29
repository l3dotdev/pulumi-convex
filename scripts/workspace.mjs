import { spawnSync } from "node:child_process";
import { existsSync, readFileSync, readdirSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

export const root = fileURLToPath(new URL("../", import.meta.url));
const require = createRequire(import.meta.url);

export const commands = [
  "build",
  "build:artifacts",
  "deps:go",
  "generate",
  "generate:check",
  "generate:api",
  "generate:api:check",
  "generate:schema",
  "generate:schema:check",
  "generate:sdk",
  "generate:sdk:check",
  "generate:queries",
  "generate:queries:check",
  "generate:code:docs",
  "generate:code:docs:check",
  "generate:support",
  "generate:support:check",
  "contract:check",
  "contract:refresh",
  "lint",
  "format",
  "format:check",
  "typecheck",
  "test",
  "test:engine",
  "test:cli",
  "test:sdk",
  "test:coverage",
  "test:race",
  "test:acceptance",
  "test:acceptance:report",
  "pack:check",
  "pack:candidate",
  "test:plugin:fixture",
  "test:plugin:consumer",
];

/**
 * @typedef {{ command: string, args: string[], cwd: string,
 *   requireEmptyOutput?: boolean }} Step
 * @typedef {{ go: string, gofmt: string, pulumi: string,
 *   nodeTool: (name: string, bin: string) => string,
 *   requirePath: (path: string) => void }} Tools
 * @typedef {(command: string, args: string[],
 *   options: import("node:child_process").SpawnSyncOptionsWithStringEncoding) =>
 *   { status: number | null, error?: Error, signal?: NodeJS.Signals | null,
 *     stdout?: string | null }} Spawner
 */

/**
 * Resolve installed tools without modifying the machine's PATH. GO_BINARY and
 * GOFMT_BINARY are explicit overrides, useful on Windows and in CI.
 * @returns {Tools}
 */
export function tools() {
  const installedGo = join(
    process.env.ProgramFiles ?? "C:\\Program Files",
    "Go",
    "bin",
    "go.exe",
  );
  const go =
    process.env.GO_BINARY ??
    (process.platform === "win32" && existsSync(installedGo)
      ? installedGo
      : "go");
  return {
    go,
    gofmt:
      process.env.GOFMT_BINARY ??
      (go.endsWith("go.exe") ? join(dirname(go), "gofmt.exe") : "gofmt"),
    pulumi: process.env.PULUMI_BINARY ?? "pulumi",
    nodeTool(name, bin) {
      const manifest = require.resolve(`${name}/package.json`);
      const metadata = JSON.parse(readFileSync(manifest, "utf8"));
      const entry =
        typeof metadata.bin === "string" ? metadata.bin : metadata.bin?.[bin];
      if (typeof entry !== "string") {
        throw new Error(`Installed ${name} package does not declare ${bin}`);
      }
      return resolve(dirname(manifest), entry);
    },
    requirePath(path) {
      if (!existsSync(join(root, path))) {
        throw new Error(
          `Missing ${path}. This command requires that implementation/generated artifact; it is not a successful no-op.`,
        );
      }
    },
  };
}

/** @returns {string[]} */
export function goFiles(directory = join(root, "provider")) {
  return readdirSync(directory, { withFileTypes: true })
    .flatMap((entry) => {
      if (["bin", "node_modules", ".git"].includes(entry.name)) return [];
      const path = join(directory, entry.name);
      if (entry.isDirectory()) return goFiles(path);
      if (!entry.isFile() || !entry.name.endsWith(".go")) return [];
      return /^\/\/ Code generated .* DO NOT EDIT\./m.test(
        readFileSync(path, "utf8"),
      )
        ? []
        : [path];
    })
    .sort();
}

/**
 * Declarative command dispatch is tested without running live services.
 * @param {string} command
 * @param {Tools} selected
 * @returns {Step[]}
 */
export function stepsFor(command, selected = tools()) {
  const provider = join(root, "provider");
  /** @param {string[]} args @returns {Step} */
  const go = (args) => ({ command: selected.go, args, cwd: provider });
  /** @param {string} name @param {string} bin @param {string[]} args @returns {Step} */
  const nodeTool = (name, bin, args) => ({
    command: process.execPath,
    args: [selected.nodeTool(name, bin), ...args],
    cwd: root,
  });
  /** @param {string} path @param {string[]} [args] @returns {Step} */
  const script = (path, args = []) => {
    selected.requirePath(path);
    return {
      command: process.execPath,
      args: [join(root, path), ...args],
      cwd: root,
    };
  };

  switch (command) {
    case "deps:go":
      return [go(["mod", "download"])];
    case "build":
      return [
        go([
          "build",
          "-o",
          join(
            "bin",
            `pulumi-resource-convex${process.platform === "win32" ? ".exe" : ""}`,
          ),
          "./cmd/pulumi-resource-convex",
        ]),
        script("scripts/build-sdk.mjs"),
      ];
    case "build:artifacts":
      return [script("scripts/build-artifacts.mjs")];
    case "generate":
      selected.requirePath("provider/cmd/pulumi-gen-convex/main.go");
      return [
        go(["generate", "./..."]),
        go(["run", "./cmd/pulumi-gen-convex"]),
        go(["run", "./tools/queries"]),
        go(["run", "./tools/code-docs"]),
        go(["run", "./tools/sdk"]),
        script("scripts/support-matrix.mjs"),
      ];
    case "generate:check":
      return [script("scripts/generation-check.mjs")];
    case "generate:api":
      return [go(["generate", "."])];
    case "generate:api:check":
      return [go(["run", "./tools/contract", "-check-generated"])];
    case "generate:schema":
      return [go(["run", "./cmd/pulumi-gen-convex"])];
    case "generate:schema:check":
      return [go(["run", "./cmd/pulumi-gen-convex", "-check"])];
    case "generate:sdk":
      return [go(["run", "./tools/sdk"])];
    case "generate:sdk:check":
      return [go(["run", "./tools/sdk", "-check"])];
    case "generate:queries":
      return [go(["run", "./tools/queries"])];
    case "generate:queries:check":
      return [go(["run", "./tools/queries", "-check"])];
    case "generate:code:docs":
      return [go(["run", "./tools/code-docs"])];
    case "generate:code:docs:check":
      return [go(["run", "./tools/code-docs", "-check"])];
    case "generate:support":
      return [script("scripts/support-matrix.mjs")];
    case "generate:support:check":
      return [script("scripts/support-matrix.mjs", ["--check"])];
    case "contract:check":
      return [
        go(["run", "./tools/contract"]),
        go(["run", "./tools/queries", "-check"]),
        go(["run", "./tools/code-docs", "-check"]),
        script("scripts/support-matrix.mjs", ["--check"]),
      ];
    case "contract:refresh":
      return [
        go(["run", "./tools/contract", "-refresh"]),
        go(["generate", "."]),
      ];
    case "lint":
      return [
        nodeTool("oxlint", "oxlint", ["--deny-warnings", "."]),
        go(["vet", "-tags=engine,acceptance", "./..."]),
        go([
          "run",
          "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0",
          "run",
          "--config",
          "../.golangci.yml",
        ]),
        go([
          "run",
          "github.com/rhysd/actionlint/cmd/actionlint@v1.7.12",
          "-shellcheck=",
          "-pyflakes=",
          "../.github/workflows/offline.yml",
          "../.github/workflows/acceptance.yml",
          "../.github/workflows/candidate.yml",
        ]),
      ];
    case "format":
    case "format:check":
      return [
        nodeTool("prettier", "prettier", [
          command === "format" ? "--write" : "--check",
          ".",
        ]),
        {
          command: selected.gofmt,
          args: [command === "format" ? "-w" : "-l", ...goFiles()],
          cwd: root,
          requireEmptyOutput: command === "format:check",
        },
      ];
    case "typecheck":
      return [
        script("scripts/build-sdk.mjs"),
        nodeTool("typescript", "tsc", [
          "--project",
          "tsconfig.json",
          "--noEmit",
        ]),
      ];
    case "test":
      return [
        {
          command: process.execPath,
          args: [
            "--test",
            ...readdirSync(join(root, "scripts"))
              .filter((name) => name.endsWith(".test.mjs"))
              .sort()
              .map((name) => join(root, "scripts", name)),
          ],
          cwd: root,
        },
        go(["test", "./..."]),
      ];
    case "test:cli":
      return [
        script("provider/tests/cli-compatibility/compatibility.test.mjs"),
        go(["test", "-count=1", "-tags=cli", "./tests/cli-workspace/..."]),
      ];
    case "test:sdk":
      return [
        script("scripts/build-sdk.mjs"),
        nodeTool("vitest", "vitest", ["run", "--config", "vitest.config.mts"]),
        script("scripts/sdk-coverage.mjs"),
      ];
    case "test:coverage":
      return [script("scripts/go-coverage.mjs")];
    case "test:race":
      return [
        go([
          "test",
          "-race",
          "-count=1",
          "-timeout=10m",
          "./internal/management",
          "./internal/code",
          "./internal/resources",
          "./internal/operations",
          "./internal/configuration",
        ]),
      ];
    case "test:engine":
      selected.requirePath("provider/tests/engine");
      return [
        script("scripts/build-sdk.mjs"),
        go([
          "test",
          "-count=1",
          "-v",
          "-timeout=45m",
          "-tags=engine",
          "./tests/engine/...",
        ]),
      ];
    case "test:acceptance":
      selected.requirePath("provider/tests/acceptance");
      return [
        go([
          "test",
          "-v",
          "-count=1",
          "-tags=acceptance",
          "./tests/acceptance/...",
        ]),
      ];
    case "test:acceptance:report":
      return [script("scripts/acceptance-report.mjs")];
    case "pack:check":
      return [script("scripts/package-check.mjs")];
    case "pack:candidate":
      return [
        script("scripts/build-sdk.mjs"),
        script("scripts/package-candidate.mjs"),
      ];
    case "test:plugin:fixture":
      return [script("scripts/plugin-fixture-check.mjs")];
    case "test:plugin:consumer":
      return [script("scripts/package-check.mjs", ["--plugin-fixture"])];
    default:
      throw new Error(
        `Unknown command ${command}. Available: ${commands.join(", ")}`,
      );
  }
}

/**
 * Execute directly, never through a platform-specific shell.
 * @param {Step[]} steps
 * @param {Spawner} [spawn]
 */
export function runSteps(steps, spawn = spawnSync) {
  for (const step of steps) {
    const result = spawn(step.command, step.args, {
      cwd: step.cwd,
      shell: false,
      env: process.env,
      encoding: "utf8",
      stdio: step.requireEmptyOutput ? "pipe" : "inherit",
    });
    if (result.error) throw result.error;
    if (result.status !== 0) {
      throw new Error(
        `${step.command} failed (${result.signal ?? result.status ?? "no status"})`,
      );
    }
    if (step.requireEmptyOutput && result.stdout?.trim()) {
      throw new Error(`Unformatted Go files:\n${result.stdout}`);
    }
  }
}
