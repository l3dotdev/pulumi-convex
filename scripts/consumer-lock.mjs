import { createHash } from "node:crypto";
import { parse, stringify } from "yaml";

/**
 * Reuse the reviewed registry resolutions, not a developer's metadata cache.
 * Only the packed SDK's local tarball record is new. No registry resolution or
 * installation occurs while constructing this external consumer's lockfile.
 * @param {string} source
 * @param {string} archive
 * @param {Buffer} bytes
 * @param {{name: string, version: string, dependencies: Record<string, string>}} sdk
 */
export function consumerLock(source, archive, bytes, sdk) {
  const lock = parse(source);
  if (
    lock.lockfileVersion !== "9.0" ||
    !lock.packages ||
    !lock.snapshots ||
    !/^[\w.-]+\.tgz$/.test(archive) ||
    sdk.name !== "@l3dev/pulumi-convex"
  ) {
    throw new Error(
      "Packed consumer requires a v9 lock and a local SDK archive",
    );
  }
  const installed = lock.importers?.["sdk/nodejs"];
  const pulumi = installed?.dependencies?.["@pulumi/pulumi"];
  const devDependencies = installed?.devDependencies;
  if (
    !pulumi ||
    !devDependencies?.typescript ||
    !devDependencies?.["@types/node"] ||
    Object.keys(devDependencies).length !== 2 ||
    typeof pulumi.version !== "string" ||
    sdk.dependencies["@pulumi/pulumi"] !== pulumi.specifier ||
    !lock.snapshots[`@pulumi/pulumi@${pulumi.version}`]
  ) {
    throw new Error(
      "Packed consumer SDK dependencies are missing from the reviewed lock",
    );
  }
  const version = pulumi.version.split("(")[0];
  const peers = pulumi.version.slice(version.length);
  const file = `file:${archive}`;
  const key = `${sdk.name}@${file}`;
  const transitive = new Set([
    ...Object.keys(
      lock.packages[`@pulumi/pulumi@${version}`]?.peerDependencies ?? {},
    ),
    ...(lock.snapshots[`@pulumi/pulumi@${pulumi.version}`]
      .transitivePeerDependencies ?? []),
  ]);
  const manifest = {
    name: "convex-isolated-packed-consumer",
    private: true,
    version: "1.0.0",
    dependencies: { [sdk.name]: file, "@pulumi/pulumi": version },
    devDependencies: Object.fromEntries(
      Object.entries(devDependencies).map(([name, entry]) => [
        name,
        /** @type {{specifier: string}} */ (entry).specifier,
      ]),
    ),
  };
  lock.importers = {
    ".": {
      dependencies: {
        [sdk.name]: { specifier: file, version: file + peers },
        "@pulumi/pulumi": { specifier: version, version: pulumi.version },
      },
      devDependencies,
    },
  };
  lock.packages[key] = {
    resolution: {
      integrity: `sha512-${createHash("sha512").update(bytes).digest("base64")}`,
      tarball: file,
    },
    version: sdk.version,
  };
  lock.snapshots[key + peers] = {
    dependencies: { "@pulumi/pulumi": pulumi.version },
    transitivePeerDependencies: [...transitive].sort(),
  };
  return { manifest, lockfile: stringify(lock) };
}
