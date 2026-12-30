import assert from "node:assert/strict";
import test from "node:test";
import { validatePackedSDK } from "./package-policy.mjs";

const manifest = {
  name: "@l3dev/pulumi-convex",
  license: "MIT",
  version: "1.0.0",
  pulumi: {
    name: "convex",
    version: "1.0.0",
    resource: true,
    server:
      "https://github.com/l3dotdev/pulumi-convex/releases/download/v${VERSION}",
  },
  repository: "https://github.com/l3dotdev/pulumi-convex",
  main: "bin/index.js",
  types: "bin/index.d.ts",
  dependencies: { "@pulumi/pulumi": "^3.278.0" },
};
const files = [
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
];
test("packed SDK policy rejects missing artifacts, version drift and runtime CLI/workspace dependencies", () => {
  validatePackedSDK(manifest, files);
  for (const file of files) {
    assert.throws(
      () =>
        validatePackedSDK(
          manifest,
          files.filter((entry) => entry !== file),
        ),
      /missing required/,
    );
  }
  assert.throws(
    () => validatePackedSDK({ ...manifest, version: "2.0.0" }, files),
    /metadata/,
  );
  assert.throws(
    () => validatePackedSDK({ ...manifest, license: undefined }, files),
    /metadata/,
  );
  for (const dependencies of [
    { ...manifest.dependencies, convex: "1.52.0" },
    { "@pulumi/pulumi": "workspace:*" },
    { "@convex-dev/platform": "1.0.0" },
    {},
  ]) {
    assert.throws(
      () => validatePackedSDK({ ...manifest, dependencies }, files),
      /depend only/,
    );
  }
  assert.throws(
    () =>
      validatePackedSDK(
        { ...manifest, scripts: { postinstall: "fetch-cli" } },
        files,
      ),
    /depend only/,
  );
  for (const file of [
    "package/tests/fixture.js",
    "package/bin/source.ts",
    "package/../secret",
    "package/bin/node_modules/convex/cli.js",
  ]) {
    assert.throws(
      () => validatePackedSDK(manifest, [...files, file]),
      /unexpected/,
    );
  }
});
