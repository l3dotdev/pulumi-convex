import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { archiveBinary, selectTargets } from "./artifact-policy.mjs";
import { root, tools } from "./workspace.mjs";

const manifest = JSON.parse(
  readFileSync(join(root, "sdk/nodejs/package.json"), "utf8"),
);
const schema = JSON.parse(
  readFileSync(join(root, "provider/schema.json"), "utf8"),
);
const version = manifest.version;
if (
  !/^\d+\.\d+\.\d+$/.test(version) ||
  version !== schema.version ||
  manifest.pulumi.version !== version
) {
  throw new Error(
    "Candidate SDK/schema/plugin versions must match stable semver metadata",
  );
}
const targets = selectTargets(process.env.CONVEX_BUILD_TARGETS);
const selected = tools();
const output = join(root, "dist", `candidate-v${version}`);
mkdirSync(output, { recursive: true });
const temporaryBase =
  process.platform === "win32"
    ? join(process.env.LOCALAPPDATA ?? tmpdir(), "Temp", "opencode")
    : tmpdir();
mkdirSync(temporaryBase, { recursive: true });
const temporary = mkdtempSync(join(temporaryBase, "convex-candidate-build-"));
try {
  const artifacts = [];
  for (const target of targets) {
    const [os, arch] = target.split("-");
    const executable = `pulumi-resource-convex${os === "windows" ? ".exe" : ""}`;
    const binary = join(temporary, `${target}-${executable}`);
    const environment = {
      ...process.env,
      GOOS: os,
      GOARCH: arch,
      CGO_ENABLED: "0",
      GOTOOLCHAIN: "local",
    };
    const build = spawnSync(
      selected.go,
      [
        "build",
        "-mod=readonly",
        "-trimpath",
        "-buildvcs=false",
        "-ldflags",
        `-s -w -buildid= -X github.com/l3dev/pulumi-convex/provider/internal/version.Version=${version}`,
        "-o",
        binary,
        "./cmd/pulumi-resource-convex",
      ],
      {
        cwd: join(root, "provider"),
        env: environment,
        shell: false,
        stdio: "inherit",
        timeout: 600_000,
      },
    );
    if (build.error || build.status !== 0)
      throw new Error(`Candidate build failed for ${target}`);
    const metadata = spawnSync(selected.go, ["version", "-m", binary], {
      encoding: "utf8",
      shell: false,
    });
    if (
      metadata.status !== 0 ||
      !metadata.stdout.includes(`GOOS=${os}`) ||
      !metadata.stdout.includes(`GOARCH=${arch}`)
    ) {
      throw new Error(
        `Candidate binary platform metadata mismatch for ${target}`,
      );
    }
    const native =
      (process.platform === "win32" ? "windows" : process.platform) === os &&
      (process.arch === "x64" ? "amd64" : process.arch) === arch;
    if (native) {
      const probe = spawnSync(binary, ["--version"], {
        encoding: "utf8",
        shell: false,
        timeout: 15_000,
      });
      if (probe.status !== 0 || probe.stdout.trim() !== version)
        throw new Error("Native candidate executable version mismatch");
    }
    const archive = archiveBinary(executable, readFileSync(binary));
    const name = `pulumi-resource-convex-v${version}-${target}.tar.gz`;
    writeFileSync(join(output, name), archive);
    artifacts.push({
      name,
      target,
      sha256: createHash("sha256").update(archive).digest("hex"),
      bytes: archive.length,
      nativeVersionProbe: native ? "passed" : "not-run-cross-compiled",
    });
    console.log(
      `Built candidate ${target}; native version probe ${native ? "PASS" : "NOT RUN (cross-compiled)"}.`,
    );
  }
  artifacts.sort((a, b) => a.name.localeCompare(b.name));
  writeFileSync(
    join(output, "SHA256SUMS"),
    artifacts
      .map((artifact) => `${artifact.sha256}  ${artifact.name}\n`)
      .join(""),
  );
  writeFileSync(
    join(output, "artifacts.json"),
    JSON.stringify(
      {
        version,
        candidateOnly: true,
        published: false,
        releaseHost: "not-configured",
        liveAcceptance: "not-run",
        artifacts,
      },
      null,
      2,
    ) + "\n",
  );
  console.log(
    `Candidate archives/checksums written to dist/candidate-v${version}; nothing published or tagged.`,
  );
} finally {
  rmSync(temporary, { recursive: true, force: true });
}
