import { copyFileSync } from "node:fs";
import { join } from "node:path";
import { root, runSteps, tools } from "./workspace.mjs";

const selected = tools();
runSteps([
  {
    command: process.execPath,
    args: [
      selected.nodeTool("typescript", "tsc"),
      "--project",
      "sdk/nodejs/tsconfig.json",
    ],
    cwd: root,
  },
]);
// Generated utilities read version metadata beside their compiled JavaScript.
copyFileSync(
  join(root, "sdk/nodejs/package.json"),
  join(root, "sdk/nodejs/bin/package.json"),
);
