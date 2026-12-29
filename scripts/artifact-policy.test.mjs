import assert from "node:assert/strict";
import { gunzipSync } from "node:zlib";
import test from "node:test";
import {
  archiveBinary,
  selectTargets,
  supportedTargets,
} from "./artifact-policy.mjs";

test("candidate targets reject missing/extra/duplicated platform combinations", () => {
  assert.deepEqual(selectTargets(undefined), supportedTargets);
  assert.deepEqual(selectTargets("windows-amd64"), ["windows-amd64"]);
  for (const value of [
    "",
    "linux-riscv64",
    "linux-amd64,linux-amd64",
    "../windows-amd64",
  ]) {
    assert.throws(() => selectTargets(value), /supported targets/);
  }
});
test("candidate archive is deterministic, executable and contains only the intended root file", () => {
  const binary = Buffer.from("owned-fixture-binary");
  const archive = archiveBinary("pulumi-resource-convex.exe", binary);
  assert.deepEqual(
    archive,
    archiveBinary("pulumi-resource-convex.exe", binary),
  );
  const tar = gunzipSync(archive);
  assert.equal(
    tar.subarray(0, 100).toString().replaceAll("\0", ""),
    "pulumi-resource-convex.exe",
  );
  assert.equal(tar.subarray(100, 107).toString(), "0000755");
  assert.equal(tar.subarray(257, 262).toString(), "ustar");
  assert.deepEqual(tar.subarray(512, 512 + binary.length), binary);
  assert.equal(tar.length % 512, 0);
  assert.throws(() => archiveBinary("../escape", binary), /Archive requires/);
  assert.throws(
    () => archiveBinary("pulumi-resource-convex", Buffer.alloc(0)),
    /Archive requires/,
  );
});
