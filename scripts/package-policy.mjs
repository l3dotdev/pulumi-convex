import { releaseInputs } from "./release-policy.mjs";
import { root } from "./workspace.mjs";

/** @param {Record<string, any>} manifest @param {string[]} files */
export function validatePackedSDK(manifest, files) {
  const distribution = releaseInputs(root);
  if (
    manifest.name !== "@l3dev/pulumi-convex" ||
    manifest.license !== "MIT" ||
    manifest.version !== manifest.pulumi?.version ||
    manifest.pulumi?.name !== "convex" ||
    manifest.pulumi?.resource !== true ||
    manifest.main !== "bin/index.js" ||
    manifest.types !== "bin/index.d.ts" ||
    manifest.repository !== distribution.repository ||
    manifest.pulumi?.server !== distribution.pluginDownloadURL
  ) {
    throw new Error(
      "Packed SDK identity, entrypoints or plugin version metadata is invalid",
    );
  }
  if (
    Object.keys(manifest.dependencies ?? {}).length !== 1 ||
    typeof manifest.dependencies["@pulumi/pulumi"] !== "string" ||
    JSON.stringify(manifest.dependencies).includes("workspace:") ||
    manifest.scripts?.preinstall ||
    manifest.scripts?.install ||
    manifest.scripts?.postinstall
  ) {
    throw new Error(
      "Packed SDK must depend only on Pulumi and never install a CLI",
    );
  }
  for (const file of [
    "package/package.json",
    "package/README.md",
    "package/LICENSE",
    "package/bin/package.json",
    "package/bin/index.js",
    "package/bin/index.d.ts",
    "package/bin/utilities.js",
    "package/bin/codeDeployment.js",
    "package/bin/codeDeployment.d.ts",
    "package/bin/operations/index.js",
    "package/bin/config/index.js",
  ]) {
    if (!files.includes(file))
      throw new Error(`Packed SDK missing required file: ${file}`);
  }
  if (
    files.some(
      (file) =>
        file.includes("..") ||
        file.includes("\\") ||
        !/^package\/(?:package\.json|README\.md|LICENSE|bin\/[\w/.-]+)$/.test(
          file,
        ) ||
        /(?:^|\/)(?:node_modules|tests|overlays|provider|convex)(?:\/|$)/.test(
          file,
        ) ||
        (file.endsWith(".ts") && !file.endsWith(".d.ts")),
    )
  ) {
    throw new Error(
      "Packed SDK includes an unexpected source, fixture or dependency path",
    );
  }
}
