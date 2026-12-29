import { spawn } from "node:child_process";
import { createHash } from "node:crypto";
import { createServer } from "node:http";
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { root, tools } from "./workspace.mjs";

const version = JSON.parse(
  readFileSync(join(root, "sdk/nodejs/package.json"), "utf8"),
).version;
const os = process.platform === "win32" ? "windows" : process.platform;
const arch = process.arch === "x64" ? "amd64" : process.arch;
const name = `pulumi-resource-convex-v${version}-${os}-${arch}.tar.gz`;
const archive = readFileSync(join(root, "dist", `candidate-v${version}`, name));
const checksum = createHash("sha256").update(archive).digest("hex");
/** @type {Array<string | undefined>} */
const requests = [];
/** @type {string[]} */
const unexpected = [];
const server = createServer((request, response) => {
  requests.push(request.url);
  if (request.method !== "GET" || request.url !== "/" + name) {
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
await new Promise((resolve) =>
  server.listen(0, "127.0.0.1", () => resolve(undefined)),
);
const address = server.address();
if (!address || typeof address === "string")
  throw new Error("Candidate loopback server unavailable");
const endpoint = `http://127.0.0.1:${address.port}`;
const base =
  process.platform === "win32"
    ? join(process.env.LOCALAPPDATA ?? tmpdir(), "Temp", "opencode")
    : tmpdir();
mkdirSync(base, { recursive: true });
const temporary = mkdtempSync(join(base, "convex-uncached-plugin-fixture-"));
/** @param {string} executable @param {string[]} args @param {string} home
 * @returns {Promise<{code: number | null, stdout: string}>} */
function run(executable, args, home) {
  return new Promise((resolve, reject) => {
    const child = spawn(executable, args, {
      cwd: temporary,
      shell: false,
      windowsHide: true,
      env: {
        ...process.env,
        PULUMI_HOME: home,
        PULUMI_SKIP_UPDATE_CHECK: "true",
        PULUMI_IGNORE_AMBIENT_PLUGINS: "true",
        PULUMI_ACCESS_TOKEN: "",
        PULUMI_DISABLE_AUTOMATIC_PLUGIN_ACQUISITION: "true",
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
    child.stderr.resume(); // No raw child logs are persisted or forwarded.
    child.on("error", reject);
    child.on("close", (code) => resolve({ code, stdout }));
  });
}
try {
  const pulumi = tools().pulumi;
  const home = join(temporary, "empty pulumi home");
  const installed = join(
    home,
    "plugins",
    `resource-convex-v${version}`,
    `pulumi-resource-convex${os === "windows" ? ".exe" : ""}`,
  );
  if (existsSync(installed))
    throw new Error("Candidate acquisition home was not empty");
  const result = await run(
    pulumi,
    [
      "plugin",
      "install",
      "resource",
      "convex",
      version,
      "--exact",
      "--server",
      endpoint,
      "--checksum",
      checksum,
      "--non-interactive",
    ],
    home,
  );
  if (result.code !== 0 || !existsSync(installed))
    throw new Error("Uncached candidate archive acquisition failed");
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
      endpoint,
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
    `Uncached ${os}-${arch} candidate archive acquisition/version/checksum fixture PASS; packed-SDK real download-host metadata NOT RUN (not configured).`,
  );
} finally {
  server.closeAllConnections();
  await new Promise((resolve) => server.close(() => resolve(undefined)));
  rmSync(temporary, { recursive: true, force: true });
}
