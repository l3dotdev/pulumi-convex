import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { releaseInputs } from "./release-policy.mjs";
import { root } from "./workspace.mjs";

const config = releaseInputs(root);
const pnpm = process.env.npm_execpath;
if (!pnpm || !existsSync(pnpm) || !/pnpm\.(?:c?js|mjs)$/.test(pnpm))
  throw new Error(
    "Use the pinned installed pnpm to prepare candidate SDK artifacts",
  );
const output = join(root, "dist", `candidate-v${config.candidateVersion}`);
const file = join(output, "artifacts.json");
const metadata = JSON.parse(readFileSync(file, "utf8"));
if (
  metadata.version !== config.candidateVersion ||
  metadata.repository !== config.repository ||
  metadata.releaseHost !== config.pluginDownloadURL
) {
  throw new Error(
    "Build matching native candidate artifacts before packing the SDK",
  );
}
const result = spawnSync(
  process.execPath,
  [pnpm, "pack", "--pack-destination", output],
  { cwd: join(root, "sdk/nodejs"), shell: false, stdio: "inherit" },
);
if (result.status !== 0 || result.error)
  throw new Error("Candidate SDK pack failed");
const name = `l3dev-pulumi-convex-${config.candidateVersion}.tgz`;
const bytes = readFileSync(join(output, name));
metadata.sdk = {
  name,
  bytes: bytes.length,
  sha256: createHash("sha256").update(bytes).digest("hex"),
  npmPackage: config.npmPackage,
};
writeFileSync(file, JSON.stringify(metadata, null, 2) + "\n");
writeFileSync(
  join(output, "SHA256SUMS"),
  [...metadata.artifacts, metadata.sdk]
    .map((artifact) => `${artifact.sha256}  ${artifact.name}\n`)
    .sort()
    .join(""),
);
console.log(
  "Candidate SDK/plugin files prepared with reviewed GitHub metadata; no tag, release, npm publication or attestation created.",
);
