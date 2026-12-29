import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import test from "node:test";
import { releaseInputs, validateReleaseInputs } from "./release-policy.mjs";
import { root } from "./workspace.mjs";

/** @param {string} path */
const read = (path) => JSON.parse(readFileSync(join(root, path), "utf8"));
const config = read("provider/internal/releaseconfig/config.json");
const manifest = read("sdk/nodejs/package.json");
const schema = read("provider/schema.json");
test("release inputs tie the authorized GitHub repository, archive template and all candidate versions together", () => {
  assert.equal(
    releaseInputs(root).repository,
    "https://github.com/l3dotdev/pulumi-convex",
  );
  for (const field of Object.keys(config)) {
    const changed = { ...config };
    delete changed[field];
    assert.throws(
      () => validateReleaseInputs(changed, manifest, schema),
      /release|provenance/,
    );
  }
  assert.throws(
    () =>
      validateReleaseInputs(config, { ...manifest, version: "2.0.0" }, schema),
    /differs/,
  );
  assert.throws(
    () =>
      validateReleaseInputs(
        config,
        { ...manifest, pulumi: { ...manifest.pulumi, server: "" } },
        schema,
      ),
    /differs/,
  );
  assert.throws(
    () =>
      validateReleaseInputs(config, manifest, {
        ...schema,
        pluginDownloadURL: "",
      }),
    /differs/,
  );
  assert.throws(
    () =>
      validateReleaseInputs(
        { ...config, repository: "https://user:token@github.com/owner/repo" },
        manifest,
        schema,
      ),
    /release/,
  );
});
