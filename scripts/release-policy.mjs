import { readFileSync } from "node:fs";
import { join } from "node:path";

/** Validate shared, reviewed inputs without network access or publication.
 * @param {Record<string, any>} config @param {Record<string, any>} manifest
 * @param {Record<string, any>} schema */
export function validateReleaseInputs(config, manifest, schema) {
  if (
    config.schemaVersion !== 1 ||
    !/^https:\/\/github\.com\/[A-Za-z0-9_-]+\/[A-Za-z0-9_-]+$/.test(
      config.repository ?? "",
    ) ||
    !/^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$/.test(
      config.candidateVersion ?? "",
    ) ||
    config.pluginDownloadURL !==
      `${config.repository}/releases/download/v\${VERSION}` ||
    config.npmPackage !== "@l3dev/pulumi-convex" ||
    config.provenanceWorkflow !== ".github/workflows/candidate.yml" ||
    !config.defaultBranch
  )
    throw new Error(
      "Missing or inconsistent reviewed release repository, version, archive host or provenance inputs",
    );
  if (
    manifest.name !== config.npmPackage ||
    manifest.version !== config.candidateVersion ||
    manifest.pulumi?.version !== config.candidateVersion ||
    manifest.pulumi?.server !== config.pluginDownloadURL ||
    manifest.repository !== config.repository ||
    schema.version !== config.candidateVersion ||
    schema.repository !== config.repository ||
    schema.pluginDownloadURL !== config.pluginDownloadURL
  )
    throw new Error(
      "Candidate SDK/schema/native download identity differs from reviewed release inputs; regenerate before building",
    );
  return config;
}

/** @param {string} base */
export function releaseInputs(base) {
  /** @param {string} file */
  const read = (file) => JSON.parse(readFileSync(join(base, file), "utf8"));
  return validateReleaseInputs(
    read("provider/internal/releaseconfig/config.json"),
    read("sdk/nodejs/package.json"),
    read("provider/schema.json"),
  );
}
