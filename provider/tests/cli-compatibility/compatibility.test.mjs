import assert from "node:assert/strict";
import { createRequire, Module } from "node:module";
import { mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import test from "node:test";
import "./raw-cli.test.mjs";

const require = createRequire(import.meta.url);
const packageDirectory = dirname(require.resolve("convex/package.json"));
const metadata = JSON.parse(
  await readFile(join(packageDirectory, "package.json"), "utf8"),
);
assert.equal(metadata.version, "1.52.0");
assert.equal(metadata.engines.node, ">=22.0.0");

test("pinned real deploy preflight suppresses AuthKit in apply and dry-run without relaxing safeguards", async () => {
  const base =
    process.platform === "win32"
      ? join(process.env.LOCALAPPDATA ?? tmpdir(), "Temp", "opencode")
      : tmpdir();
  await mkdir(base, { recursive: true });
  const directory = await mkdtemp(join(base, "convex-preflight-"));
  const previousDirectory = process.cwd();
  const originalFetch = globalThis.fetch;
  globalThis.fetch = async () => {
    throw new Error("Unexpected network request in pinned preflight fixture");
  };
  let integrationCalls = 0;
  const observedPushes = [];
  const pushBoundary = new Error(
    "Controlled push boundary; no backend request",
  );
  const integrationBoundary = new Error(
    "Controlled forbidden-integration canary",
  );
  const bundleFile = join(packageDirectory, "dist/cli.bundle.cjs");
  const bundle = await readFile(bundleFile, "utf8");
  assert.equal(bundle.split("void main();").length, 2);
  // Load the shipped self-contained bundle (not unbundled files that depend
  // on unpublished CLI development dependencies). Only main dispatch is
  // replaced with a test adapter. The safety logic/config parser is unchanged.
  const adapter = `
module.exports = {
  deployToDeployment, nodeFs,
  setBoundaries(integration, push) {
    ensureAuthKitProvisionedBeforeBuild = integration;
    runPush = push;
    showSpinner = () => {};
  }
};`;
  const fixtureModule = new Module(bundleFile);
  fixtureModule.filename = bundleFile;
  fixtureModule.paths = Module._nodeModulePaths(packageDirectory);
  try {
    await writeFile(
      join(directory, "package.json"),
      JSON.stringify({ name: "protected-preflight-fixture", private: true }),
    );
    await writeFile(
      join(directory, "convex.json"),
      JSON.stringify({
        functions: "convex",
        authKit: {
          dev: {},
          preview: {},
          prod: { environmentType: "production" },
        },
      }),
    );
    await mkdir(join(directory, "convex"));
    process.chdir(directory);
    fixtureModule._compile(bundle.replace("void main();", adapter), bundleFile);
    const { nodeFs, deployToDeployment, setBoundaries } = fixtureModule.exports;
    setBoundaries(
      async () => {
        integrationCalls++;
        throw integrationBoundary;
      },
      async (_ctx, options) => {
        observedPushes.push(options);
        throw pushBoundary;
      },
    );
    const context = {
      fs: nodeFs,
      deprecationMessagePrinted: false,
      crash: async () => {
        throw new Error("Unexpected CLI configuration failure");
      },
      bigBrainAuth: () => null,
      registerCleanup: () => "fixture",
      removeCleanup: () => null,
    };
    for (const deploymentType of ["prod", "dev", "preview", "custom"]) {
      for (const dryRun of [false, true]) {
        await assert.rejects(
          deployToDeployment(
            context,
            {
              url: "https://fixture.eu-west-1.convex.cloud",
              adminKey: `${deploymentType}:fixture|test-only-secret`,
              deploymentName: "fixture",
              deploymentType,
            },
            {
              dryRun,
              skipWorkosCheck: true,
              typecheck: "enable",
              typecheckComponents: true,
              codegen: "enable",
              skipLargeIndexesCheck: false,
              allowDeletingLargeIndexes: false,
              allowUnstagingSchema: false,
              message: null,
            },
          ),
          (error) => error === pushBoundary,
        );
        const options = observedPushes.at(-1);
        assert.equal(options.dryRun, dryRun);
        assert.equal(options.largeIndexDeletionCheck, "ask for confirmation");
        assert.equal(options.largeIndexBackfillCheck, "ask for confirmation");
        assert.equal(
          options.stagedValidatorDeletionCheck,
          "ask for confirmation",
        );
      }
    }
    assert.equal(integrationCalls, 0);
    assert.equal(observedPushes.length, 8);
    // Positive control: raw dry-run without suppression reaches the mutation
    // preflight before the push boundary. The canary must actually detect it.
    await assert.rejects(
      deployToDeployment(
        context,
        {
          url: "https://fixture.eu-west-1.convex.cloud",
          adminKey: "prod:fixture|test-only-secret",
          deploymentName: "fixture",
          deploymentType: "prod",
        },
        {
          dryRun: true,
          skipWorkosCheck: false,
          typecheck: "enable",
          typecheckComponents: true,
          codegen: "enable",
          skipLargeIndexesCheck: false,
          allowDeletingLargeIndexes: false,
          allowUnstagingSchema: false,
          message: null,
        },
      ),
      (error) => error === integrationBoundary,
    );
    assert.equal(integrationCalls, 1);
    assert.equal(observedPushes.length, 8);
  } finally {
    process.chdir(previousDirectory);
    globalThis.fetch = originalFetch;
    await rm(directory, { recursive: true, force: true });
  }
});
