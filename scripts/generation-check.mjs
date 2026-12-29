import { runSteps, stepsFor } from "./workspace.mjs";

// Every generator has a read-only comparison mode; none repairs the checkout.
for (const command of [
  "generate:api:check",
  "generate:schema:check",
  "generate:queries:check",
  "generate:code:docs:check",
  "generate:sdk:check",
  "generate:support:check",
]) {
  runSteps(stepsFor(command));
}
console.log(
  "Pinned API, schema, query/code documentation and Node.js SDK are current.",
);
