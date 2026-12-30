import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { createServer } from "node:http";
import { createRequire } from "node:module";
import {
  mkdir,
  mkdtemp,
  readFile,
  readdir,
  rm,
  symlink,
  writeFile,
} from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { brotliDecompressSync } from "node:zlib";
import test from "node:test";

const require = createRequire(import.meta.url);
const convexDirectory = dirname(require.resolve("convex/package.json"));
const typescriptDirectory = dirname(require.resolve("typescript/package.json"));
const hook = new URL("./network-hook.mjs", import.meta.url).href;
const metadata = JSON.parse(
  await readFile(join(convexDirectory, "package.json"), "utf8"),
);
assert.equal(metadata.version, "1.52.0");

function startResponse() {
  return {
    environmentVariables: {},
    externalDepsId: null,
    componentDefinitionPackages: {},
    appAuth: [],
    analysis: {
      "": {
        definition: {
          path: "",
          definitionType: { type: "app" },
          childComponents: [],
          httpMounts: {},
          exports: { type: "branch", branch: [] },
        },
        schema: null,
        functions: {
          "functions.js": {
            functions: [
              {
                name: "version",
                udfType: "Query",
                visibility: { kind: "public" },
                args: JSON.stringify({ type: "object", value: {} }),
                returns: JSON.stringify({ type: "string" }),
              },
            ],
          },
        },
        udfConfig: { serverVersion: "1.52.0" },
      },
    },
    app: {
      definitionPath: "",
      componentPath: "",
      args: {},
      childComponents: {},
      httpRoutes: { httpModuleRoutes: null, mounts: [] },
      exports: {},
    },
    schemaChange: {},
  };
}

async function runCLI(directory, file, endpoint, dryRun) {
  const environment = {};
  for (const key of [
    "PATH",
    "SystemRoot",
    "WINDIR",
    "SystemDrive",
    "COMSPEC",
    "PATHEXT",
    "LANG",
    "LC_ALL",
    "TZ",
  ]) {
    if (process.env[key]) environment[key] = process.env[key];
  }
  const home = join(directory, ".private-home");
  const temporary = join(directory, ".private-temp");
  await mkdir(home, { recursive: true });
  await mkdir(temporary, { recursive: true });
  Object.assign(environment, {
    HOME: home,
    USERPROFILE: home,
    APPDATA: home,
    LOCALAPPDATA: home,
    XDG_CONFIG_HOME: home,
    XDG_CACHE_HOME: home,
    TMP: temporary,
    TEMP: temporary,
    TMPDIR: temporary,
    CI: "1",
    NO_COLOR: "1",
    FORCE_COLOR: "0",
    DO_NOT_TRACK: "1",
    CONVEX_CLI_FIXTURE_ENDPOINT: endpoint,
  });
  const args = [
    "--import",
    hook,
    join(convexDirectory, "bin/main.js"),
    "deploy",
    "--env-file",
    file,
    "--skip-workos-check",
    "--typecheck",
    "enable",
    "--codegen",
    "enable",
  ];
  if (dryRun) args.push("--dry-run");
  const child = spawn(process.execPath, args, {
    cwd: directory,
    env: environment,
    shell: false,
    stdio: ["ignore", "pipe", "pipe"],
    signal: AbortSignal.timeout(30000),
  });
  let stdout = "";
  let stderr = "";
  const safe = (text) => text.replaceAll("cli-fixture-secret", "[redacted]");
  child.stdout.setEncoding("utf8").on("data", (data) => {
    stdout = (stdout + data).slice(0, 65536);
  });
  child.stderr.setEncoding("utf8").on("data", (data) => {
    stderr = (stderr + data).slice(0, 65536);
  });
  const exit = await new Promise((resolve, reject) => {
    child.once("error", () =>
      reject(
        new Error(
          `Pinned CLI process failed or timed out: ${safe(stdout)}\n${safe(stderr)}`,
        ),
      ),
    );
    child.once("close", (code) => resolve(code));
  });
  // Never dump a raw child result containing fixture secrets.
  assert.equal(exit, 0, `Pinned CLI failed: ${safe(stdout)}\n${safe(stderr)}`);
  return { stdout: safe(stdout), stderr: safe(stderr) };
}

test("unmodified pinned CLI existing prod/dev/preview/custom pushes and dry-runs use only fixture backend", async () => {
  const base =
    process.platform === "win32"
      ? join(process.env.LOCALAPPDATA ?? tmpdir(), "Temp", "opencode")
      : tmpdir();
  await mkdir(base, { recursive: true });
  const root = await mkdtemp(join(base, "convex-raw-cli-"));
  const requests = [];
  const unexpected = [];
  let activeDryRun = false;
  let expectedKey = "";
  let functionsPath = "convex";
  let activations = 0;
  const server = createServer(async (request, response) => {
    try {
      const chunks = [];
      for await (const chunk of request) chunks.push(chunk);
      let bytes = Buffer.concat(chunks);
      if (request.headers["content-encoding"] === "br") {
        bytes = brotliDecompressSync(bytes);
      }
      const body = bytes.length === 0 ? {} : JSON.parse(bytes.toString("utf8"));
      const path = new URL(request.url, "http://fixture").pathname;
      const host = request.headers["x-fixture-original-host"];
      requests.push({ path, host, method: request.method });
      response.setHeader("Content-Type", "application/json");
      if (path.endsWith("/deployment/url_for_key")) {
        assert.equal(body.deployKey, expectedKey);
        response.end(JSON.stringify("https://fixture.eu-west-1.convex.cloud"));
      } else if (path.endsWith("/deployment/team_and_project_for_key")) {
        assert.equal(body.deployKey, expectedKey);
        response.end(
          JSON.stringify({
            team: "fixture-team",
            project: "fixture-project",
            teamId: 1,
            projectId: 2,
            reference: "existing",
            isDefault: false,
          }),
        );
      } else if (path === "/api/get_config_hashes") {
        assert.equal(body.adminKey, expectedKey);
        response.end(
          JSON.stringify({
            config: { functions: functionsPath + "/" },
            moduleHashes: [],
            nodeDependencies: [],
            udfServerVersion: "1.52.0",
          }),
        );
      } else if (path === "/api/deploy2/evaluate_schema") {
        assert.equal(body.adminKey, expectedKey);
        assert.equal(body.dryRun, activeDryRun);
        response.end(
          JSON.stringify({
            componentSchemaEvaluations: {},
            newComponentDefinitions: [],
          }),
        );
      } else if (path === "/api/deploy2/start_push") {
        assert.equal(body.adminKey, expectedKey);
        assert.equal(body.dryRun, activeDryRun);
        assert.ok(body.appDefinition.changedModules.length > 0);
        response.end(JSON.stringify(startResponse()));
      } else if (path === "/api/deploy2/wait_for_schema") {
        assert.equal(body.dryRun, activeDryRun);
        response.end(JSON.stringify({ type: "complete" }));
      } else if (path === "/api/deploy2/finish_push") {
        assert.equal(body.adminKey, expectedKey);
        assert.equal(body.dryRun, activeDryRun);
        if (!body.dryRun) activations++;
        response.end(
          JSON.stringify({
            authDiff: { added: [], removed: [] },
            definitionDiffs: {},
            componentDiffs: {},
          }),
        );
      } else if (path === "/api/deploy2/report_push_completed") {
        assert.equal(activeDryRun, false);
        response.end("{}");
      } else if (
        host === "version.convex.dev" &&
        path === "/v1/version" &&
        request.method === "GET"
      ) {
        response.end(JSON.stringify({ message: null }));
      } else if (host === "registry.npmjs.org" && path.includes("convex")) {
        response.end(JSON.stringify({ version: "1.52.0" }));
      } else {
        unexpected.push({ path, host, method: request.method });
        response.statusCode = 400;
        response.end(JSON.stringify({ code: "UnexpectedFixtureRequest" }));
      }
    } catch {
      unexpected.push({
        path: "fixture-contract-failure",
        host: "loopback",
        method: request.method,
      });
      response.statusCode = 400;
      response.end(JSON.stringify({ code: "FixtureContractFailure" }));
    }
  });
  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
  const endpoint = `http://127.0.0.1:${server.address().port}`;
  try {
    for (const kind of ["prod", "dev", "preview", "custom"]) {
      // Cover the CLI's literal custom functions path in both execution modes.
      functionsPath = kind === "prod" ? "convex" : "src/backend";
      for (const dryRun of [false, true]) {
        const directory = join(root, `${kind}-${dryRun ? "preview" : "apply"}`);
        await mkdir(join(directory, "node_modules"), { recursive: true });
        await mkdir(join(directory, functionsPath, "_generated"), {
          recursive: true,
        });
        await symlink(
          convexDirectory,
          join(directory, "node_modules", "convex"),
          process.platform === "win32" ? "junction" : "dir",
        );
        await symlink(
          typescriptDirectory,
          join(directory, "node_modules", "typescript"),
          process.platform === "win32" ? "junction" : "dir",
        );
        await writeFile(
          join(directory, "package.json"),
          JSON.stringify({
            name: "isolated-raw-cli-fixture",
            private: true,
            dependencies: { convex: "1.52.0" },
            devDependencies: { typescript: "5.9.3" },
          }),
        );
        await writeFile(
          join(directory, "convex.json"),
          JSON.stringify({
            functions: "./" + functionsPath + "/",
            authKit: {
              dev: {},
              preview: {},
              prod: { environmentType: "production" },
            },
          }),
        );
        await writeFile(
          join(directory, functionsPath, "_generated", "server.ts"),
          'export { queryGeneric as query } from "convex/server";\n',
        );
        await writeFile(
          join(directory, functionsPath, "functions.ts"),
          'import { query } from "./_generated/server";\nimport { v } from "convex/values";\nexport const version = query({args:{}, returns:v.string(), handler: async () => "fixture"});\n',
        );
        await writeFile(
          join(directory, functionsPath, "tsconfig.json"),
          JSON.stringify({
            compilerOptions: {
              target: "ESNext",
              module: "ESNext",
              moduleResolution: "Bundler",
              strict: true,
              noEmit: true,
              skipLibCheck: true,
            },
            include: ["./**/*.ts"],
          }),
        );
        expectedKey = `${kind}:fixture|cli-fixture-secret`;
        activeDryRun = dryRun;
        const file = join(directory, ".execution.env");
        await writeFile(file, `CONVEX_DEPLOY_KEY=${expectedKey}\n`, {
          mode: 0o600,
        });
        const before = activations;
        const start = requests.length;
        await runCLI(directory, file, endpoint, dryRun);
        assert.equal(activations, before + (dryRun ? 0 : 1));
        assert.equal(
          unexpected.length,
          0,
          "CLI hit a forbidden/unmodeled endpoint: " +
            JSON.stringify(unexpected).replaceAll(
              "cli-fixture-secret",
              "[redacted]",
            ),
        );
        const phase = requests.slice(start);
        assert.ok(phase.some((item) => item.path.endsWith("/finish_push")));
        assert.ok(
          phase.every(
            (item) =>
              !/workos|integration|environment|claim_preview|create_deployment/.test(
                item.path,
              ),
          ),
        );
        assert.ok(
          (await readdir(join(directory, functionsPath, "_generated"))).length >
            0,
        );
      }
    }
    assert.equal(activations, 4);
  } finally {
    await new Promise((resolve, reject) =>
      server.close((error) => (error ? reject(error) : resolve())),
    );
    await rm(root, { recursive: true, force: true });
  }
});
