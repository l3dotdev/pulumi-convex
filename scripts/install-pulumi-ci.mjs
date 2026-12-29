// CI dependency setup only. Never invoked by a provider, consumer or test runner.
import { execFileSync } from "node:child_process";
import {
  appendFileSync,
  closeSync,
  mkdirSync,
  mkdtempSync,
  openSync,
  readSync,
  readdirSync,
  realpathSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { dirname, join } from "node:path";
import {
  pulumiArchive,
  pulumiVersion,
  verifyPulumiDigest,
  verifyPulumiMachine,
} from "./pulumi-cli-policy.mjs";

if (
  process.env.GITHUB_ACTIONS !== "true" ||
  !process.env.RUNNER_TEMP ||
  !process.env.GITHUB_ENV ||
  !process.env.GITHUB_PATH
) {
  throw new Error(
    "Pulumi installation is restricted to explicit CI setup; local/provider operations require an already installed CLI",
  );
}
if (
  !["X64", "ARM64"].includes(process.env.RUNNER_ARCH ?? "") ||
  process.env.RUNNER_ARCH?.toLowerCase() !== process.arch
) {
  throw new Error(
    "CI Node runtime architecture must match the native runner before installing Pulumi",
  );
}
const target = pulumiArchive(process.platform, process.arch);
mkdirSync(process.env.RUNNER_TEMP, { recursive: true });
const temporary = realpathSync(
  mkdtempSync(join(process.env.RUNNER_TEMP, "pinned-native-pulumi-")),
);
try {
  const response = await fetch(target.url, {
    signal: AbortSignal.timeout(300_000),
  });
  if (
    !response.ok ||
    Number(response.headers.get("content-length")) > 256 << 20
  )
    throw new Error("Cannot fetch the pinned native Pulumi archive");
  const bytes = Buffer.from(await response.arrayBuffer());
  if (bytes.length > 256 << 20)
    throw new Error("Pinned Pulumi archive exceeded the download limit");
  verifyPulumiDigest(bytes, target.checksum);
  const archive = join(temporary, target.file);
  writeFileSync(archive, bytes);
  const extracted = join(temporary, "extracted");
  mkdirSync(extracted);
  const tar =
    process.platform === "win32"
      ? join(process.env.SystemRoot ?? "C:\\Windows", "System32", "tar.exe")
      : "tar";
  execFileSync(tar, ["-xf", archive, "-C", extracted], {
    shell: false,
    timeout: 120_000,
  });
  const executable = `pulumi${process.platform === "win32" ? ".exe" : ""}`;
  /** @param {string} directory @param {number} depth @returns {string[]} */
  function binaries(directory, depth) {
    if (depth > 3) return [];
    return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
      const path = join(directory, entry.name);
      return entry.isDirectory()
        ? binaries(path, depth + 1)
        : entry.isFile() && entry.name === executable
          ? [path]
          : [];
    });
  }
  const matches = binaries(extracted, 0);
  if (matches.length !== 1 || !matches[0])
    throw new Error(
      "Pinned Pulumi archive has an unexpected executable layout",
    );
  const binary = matches[0];
  const descriptor = openSync(binary, "r");
  const header = Buffer.alloc(4096);
  let length;
  try {
    length = readSync(descriptor, header, 0, header.length, 0);
  } finally {
    closeSync(descriptor);
  }
  verifyPulumiMachine(
    header.subarray(0, length),
    process.platform,
    process.arch,
  );
  const version = execFileSync(binary, ["version"], {
    encoding: "utf8",
    shell: false,
    timeout: 15_000,
    env: { ...process.env, PULUMI_SKIP_UPDATE_CHECK: "true" },
  }).trim();
  if (version !== `v${pulumiVersion}`)
    throw new Error("Pinned native Pulumi version probe failed");
  appendFileSync(process.env.GITHUB_ENV, `PULUMI_BINARY=${binary}\n`);
  appendFileSync(process.env.GITHUB_PATH, dirname(binary) + "\n");
  console.log(
    `Verified native Pulumi ${version} for ${process.platform}/${process.arch}; checksum and executable machine match.`,
  );
} catch (error) {
  rmSync(temporary, { recursive: true, force: true });
  throw error;
}
