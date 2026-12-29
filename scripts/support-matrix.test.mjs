import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import test from "node:test";
import { renderSupport } from "./support-matrix.mjs";
import { root } from "./workspace.mjs";

/** @param {string} path */
const read = (path) => JSON.parse(readFileSync(join(root, path), "utf8"));
const document = read("provider/api/management-openapi.json");
const inventory = read("provider/api/operations.json");
const schema = read("provider/schema.json");
const cli = read("provider/api/code-compatibility.json");

test("support matrix accounts for every pinned operation and distinguishes CLI, restriction and live status", () => {
  const text = renderSupport(root, document, inventory, schema, cli);
  assert.equal(
    (text.match(/^\| `(?:GET|POST|PATCH|PUT|DELETE) /gm) ?? []).length,
    Object.keys(inventory.bindings).length,
  );
  assert.match(text, /operations\.TeamCreation/);
  assert.match(text, /restricted \/ passed \/ NOT RUN/);
  assert.match(text, /convex \*\*1\.52\.0\*\*/);
  assert.match(text, /unknown prerequisites visibly skip/);
  assert.match(text, /no synthetic diffs/);
});
test("support matrix rejects stale mappings, missing test evidence, unregistered symbols and invented live verification", () => {
  const key = "POST /projects/{project_id}/create_deployment";
  /** @type {Array<(value: Record<string, any>) => void>} */
  const mutations = [
    (value) => {
      delete value.bindings[key];
    },
    (value) => {
      value.bindings[key].contractTests = [];
    },
    (value) => {
      value.bindings[key].contractTests = [
        "internal/resources/deployment_test.go:MissingTest",
      ];
    },
    (value) => {
      value.bindings[key].surfaces = ["NonexistentResource"];
    },
    (value) => {
      value.bindings[key].liveVerification = "passed";
    },
  ];
  for (const mutation of mutations) {
    const changed = structuredClone(inventory);
    mutation(changed);
    assert.throws(() => renderSupport(root, document, changed, schema, cli));
  }
  assert.throws(
    () =>
      renderSupport(root, document, inventory, schema, {
        ...cli,
        cliVersion: "latest",
      }),
    /CLI support evidence/,
  );
  assert.throws(
    () =>
      renderSupport(root, document, inventory, schema, {
        ...cli,
        tests: ["../escape:TestFake"],
      }),
    /Invalid support evidence/,
  );
});
