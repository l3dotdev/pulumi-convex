import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import test from "node:test";
import { parse } from "yaml";
import { consumerLock } from "./consumer-lock.mjs";

test("external packed consumer reuses locked registry integrity without cached metadata or workspace links", () => {
  const source = readFileSync(
    new URL("../pnpm-lock.yaml", import.meta.url),
    "utf8",
  );
  const bytes = Buffer.from("owned archive fixture");
  const sdk = {
    name: "@l3dev/pulumi-convex",
    version: "1.0.0",
    dependencies: { "@pulumi/pulumi": "^3.278.0" },
  };
  const result = consumerLock(source, "sdk.tgz", bytes, sdk);
  const original = parse(source);
  const lock = parse(result.lockfile);
  assert.deepEqual(Object.keys(lock.importers), ["."]);
  assert.deepEqual(result.manifest.devDependencies, {
    "@types/node": "24.10.1",
    typescript: "5.9.3",
  });
  assert.equal(
    result.manifest.dependencies["@l3dev/pulumi-convex"],
    "file:sdk.tgz",
  );
  assert.ok(
    !result.lockfile.includes("link:") &&
      !result.lockfile.includes("workspace:"),
  );
  const key = `${sdk.name}@file:sdk.tgz`;
  assert.equal(
    lock.packages[key].resolution.integrity,
    `sha512-${createHash("sha512").update(bytes).digest("base64")}`,
  );
  delete lock.packages[key];
  assert.deepEqual(lock.packages, original.packages);
  for (const [key, value] of Object.entries(original.snapshots))
    assert.deepEqual(lock.snapshots[key], value);
  assert.deepEqual(result, consumerLock(source, "sdk.tgz", bytes, sdk));
  assert.throws(
    () =>
      consumerLock(source, "sdk.tgz", bytes, {
        ...sdk,
        dependencies: { "@pulumi/pulumi": "^999.0.0" },
      }),
    /reviewed lock/,
  );
  for (const invalid of [
    source.replace("lockfileVersion: '9.0'", "lockfileVersion: '8.0'"),
    source.replace("  sdk/nodejs:", "  absent-sdk:"),
  ])
    assert.throws(() => consumerLock(invalid, "sdk.tgz", bytes, sdk), /lock/);
  for (const invalid of ["../sdk.tgz", "C:\\sdk.tgz", "/sdk.tgz"])
    assert.throws(
      () => consumerLock(source, invalid, bytes, sdk),
      /local SDK archive/,
    );
});
