import { spawn, spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import { createServer } from "node:http";
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, isAbsolute, join, delimiter } from "node:path";
import { pathToFileURL } from "node:url";
import { root, tools } from "./workspace.mjs";
import { releaseInputs } from "./release-policy.mjs";

const config = releaseInputs(root);
const consumerIndex = process.argv.indexOf("--consumer");
const consumer =
  consumerIndex === -1 ? undefined : process.argv[consumerIndex + 1];
if (consumerIndex !== -1 && (!consumer || !isAbsolute(consumer)))
  throw new Error(
    "Packed consumer fixture requires an absolute external installation path",
  );
const manifest = JSON.parse(
  readFileSync(
    consumer
      ? join(consumer, "node_modules/@l3dev/pulumi-convex/package.json")
      : join(root, "sdk/nodejs/package.json"),
    "utf8",
  ),
);
if (
  manifest.pulumi?.server !== config.pluginDownloadURL ||
  manifest.version !== config.candidateVersion
)
  throw new Error(
    "Plugin acquisition metadata differs from the reviewed packed SDK",
  );
const version = manifest.version;
const os = process.platform === "win32" ? "windows" : process.platform;
const arch = process.arch === "x64" ? "amd64" : process.arch;
const name = `pulumi-resource-convex-v${version}-${os}-${arch}.tar.gz`;
const archive = readFileSync(join(root, "dist", `candidate-v${version}`, name));
const checksum = createHash("sha256").update(archive).digest("hex");
const selected = tools().pulumi;
const located = isAbsolute(selected)
  ? selected
  : spawnSync(
      process.platform === "win32" ? "where.exe" : "which",
      [selected],
      { encoding: "utf8", shell: false },
    )
      .stdout?.trim()
      .split(/\r?\n/)[0];
if (!located)
  throw new Error("Candidate fixture requires an installed Pulumi binary");
const pulumi = located;
/** @type {Array<string | undefined>} */
const requests = [];
/** @type {string[]} */
const unexpected = [];
const server = createServer((request, response) => {
  requests.push(request.url);
  if (
    request.method !== "GET" ||
    request.url !== `/releases/download/v${version}/${name}`
  ) {
    unexpected.push("unexpected candidate acquisition request");
    response.writeHead(500).end();
    return;
  }
  response.writeHead(200, {
    "Content-Type": "application/gzip",
    "Content-Length": archive.length,
  });
  response.end(archive);
});
const base =
  process.platform === "win32"
    ? join(process.env.LOCALAPPDATA ?? tmpdir(), "Temp", "opencode")
    : tmpdir();
mkdirSync(base, { recursive: true });
const temporary = mkdtempSync(join(base, "convex-uncached-plugin-fixture-"));
await new Promise((resolve) =>
  server.listen(0, "127.0.0.1", () => resolve(undefined)),
);
const address = server.address();
if (!address || typeof address === "string")
  throw new Error("Candidate loopback server unavailable");
const endpoint = `http://127.0.0.1:${address.port}`;
const serverTemplate = endpoint + "/releases/download/v${VERSION}";
const sourcePattern =
  config.pluginDownloadURL
    .split("/releases/download/")[0]
    .replace(/[.*+?^${}()|[\]\\]/g, "\\$&") + "/releases/download/.*";
/** @param {string} executable @param {string[]} args @param {string} home @param {string} [workdir]
 * @returns {Promise<{code: number | null, stdout: string}>} */
function run(executable, args, home, workdir = temporary) {
  return new Promise((resolve, reject) => {
    const child = spawn(executable, args, {
      cwd: workdir,
      shell: false,
      windowsHide: true,
      env: {
        ...process.env,
        PATH: [...new Set([dirname(process.execPath), dirname(pulumi)])].join(
          delimiter,
        ),
        NODE_OPTIONS: "",
        NODE_PATH: "",
        PULUMI_HOME: home,
        PULUMI_SKIP_UPDATE_CHECK: "true",
        PULUMI_IGNORE_AMBIENT_PLUGINS: "true",
        PULUMI_ACCESS_TOKEN: "",
        PULUMI_DISABLE_AUTOMATIC_PLUGIN_ACQUISITION: consumer
          ? "false"
          : "true",
        PULUMI_PLUGIN_DOWNLOAD_URL_OVERRIDES: `^${sourcePattern}$=${serverTemplate}`,
        PULUMI_CONFIG_PASSPHRASE: "local-plugin-fixture",
        PULUMI_BACKEND_URL: pathToFileURL(join(temporary, "backend")).href,
        CONVEX_ACCESS_TOKEN: "",
        CONVEX_DEPLOY_KEY: "",
        HTTP_PROXY: endpoint,
        HTTPS_PROXY: endpoint,
        ALL_PROXY: endpoint,
        http_proxy: endpoint,
        https_proxy: endpoint,
        all_proxy: endpoint,
        NO_PROXY: "127.0.0.1,localhost,::1",
        no_proxy: "127.0.0.1,localhost,::1",
      },
      stdio: ["ignore", "pipe", "pipe"],
      timeout: 120_000,
    });
    let stdout = "";
    child.stdout.on("data", (data) => {
      if (stdout.length < 1 << 20) stdout += data.toString();
    });
    child.stderr.resume();
    child.on("error", reject);
    child.on("close", (code) => resolve({ code, stdout }));
  });
}
try {
  const home = join(temporary, "empty pulumi home");
  const installed = join(
    home,
    "plugins",
    `resource-convex-v${version}`,
    `pulumi-resource-convex${os === "windows" ? ".exe" : ""}`,
  );
  if (existsSync(installed))
    throw new Error("Candidate acquisition home was not empty");
  mkdirSync(join(temporary, "backend"), { recursive: true });
  const noGo = await run(
    process.execPath,
    [
      "-e",
      "if(require('node:child_process').spawnSync('go',['version']).error?.code!=='ENOENT')process.exit(1)",
    ],
    home,
  );
  if (noGo.code !== 0)
    throw new Error(
      "Candidate consumer fixture unexpectedly exposes a Go toolchain",
    );
  let result;
  if (consumer) {
    writeFileSync(
      join(consumer, "Pulumi.yaml"),
      "name: packed-convex-plugin-fixture\nruntime: nodejs\n",
    );
    writeFileSync(
      join(consumer, "index.js"),
      `
const pulumi = require("@pulumi/pulumi");
const convex = require("@l3dev/pulumi-convex");
const provider = new convex.Provider("fixture-provider", {
  accessToken: pulumi.secret("offline-plugin-fixture"), teamId: "0",
  endpoint: ${JSON.stringify(endpoint + "/v1")}, insecureDevelopment: true,
});
new convex.Project("fixture-project", {name:"Candidate fixture"}, {provider});
`,
    );
    const init = await run(
      pulumi,
      ["stack", "init", "fixture", "--non-interactive"],
      home,
      consumer,
    );
    if (init.code !== 0)
      throw new Error("Cannot initialize isolated packed-consumer stack");
    result = await run(
      pulumi,
      ["preview", "--stack", "fixture", "--non-interactive"],
      home,
      consumer,
    );
  } else {
    result = await run(
      pulumi,
      [
        "plugin",
        "install",
        "resource",
        "convex",
        version,
        "--exact",
        "--server",
        manifest.pulumi.server,
        "--checksum",
        checksum,
        "--non-interactive",
      ],
      home,
    );
  }
  if (result.code !== 0 || !existsSync(installed))
    throw new Error("Uncached candidate archive acquisition/preview failed");
  const probe = await run(installed, ["--version"], home);
  if (probe.code !== 0 || probe.stdout.trim() !== version)
    throw new Error("Acquired candidate plugin version mismatch");
  const rejected = await run(
    pulumi,
    [
      "plugin",
      "install",
      "resource",
      "convex",
      version,
      "--exact",
      "--server",
      manifest.pulumi.server,
      "--checksum",
      "0".repeat(64),
      "--non-interactive",
    ],
    join(temporary, "bad-checksum home"),
  );
  if (rejected.code === 0)
    throw new Error("Candidate acquisition accepted an incorrect checksum");
  if (unexpected.length || requests.length < 2)
    throw new Error(
      "Candidate fixture was bypassed or unexpected networking occurred",
    );
  console.log(
    `Uncached ${os}-${arch} ${consumer ? "packed-SDK automatic acquisition and engine preview" : "SDK archive metadata acquisition"}/version/checksum fixture PASS without Go; real GitHub assets not yet published or verified.`,
  );
} finally {
  server.closeAllConnections();
  await new Promise((resolve) => server.close(() => resolve(undefined)));
  rmSync(temporary, { recursive: true, force: true });
}
