import assert from "node:assert/strict";
import test from "node:test";
import { liveScopes, summarizeAcceptance } from "./acceptance-report.mjs";

/** @param {string} action @param {string} name */
const event = (action, name) =>
  JSON.stringify({ Action: action, Package: "fixture", Test: name });
test("acceptance evidence distinguishes not-run, partial skips and failure without persisting raw output", () => {
  assert.equal(
    summarizeAcceptance(event("skip", "TestCode"), 0).status,
    "not-run",
  );
  assert.equal(
    summarizeAcceptance(event("pass", "TestProject"), 0).status,
    "passed-subset",
  );
  assert.equal(
    summarizeAcceptance(
      event("pass", "TestProject") + "\n" + event("skip", "TestCode"),
      0,
    ).status,
    "passed-with-skips",
  );
  assert.equal(
    summarizeAcceptance(event("fail", "TestProject"), 1).status,
    "failed",
  );
  assert.equal(
    summarizeAcceptance(event("pass", "TestProject"), null).status,
    "failed",
  );
  const raw = JSON.stringify({
    Action: "output",
    Package: "fixture",
    Output: "secret-sentinel",
  });
  const report = summarizeAcceptance(
    raw + "\n" + event("skip", "TestProject"),
    0,
  );
  assert.equal(report.comprehensiveLivePass, false);
  assert.ok(!JSON.stringify(report).includes("secret-sentinel"));
  assert.throws(() => summarizeAcceptance(raw, 0), /No tagged acceptance/);
  assert.throws(() => summarizeAcceptance("invalid", 0));
});
test("manual live scopes do not promote ordinary tests or invent restricted execution", () => {
  assert.deepEqual(liveScopes.ordinary.flags, {});
  assert.equal(liveScopes.restricted.pattern, "");
  assert.equal(
    liveScopes["code-dry-run"].flags.CONVEX_ACCEPTANCE_CODE_DRY_RUN,
    "1",
  );
  assert.equal(liveScopes.code.flags.CONVEX_ACCEPTANCE_CREDENTIALS, "1");
});
