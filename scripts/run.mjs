import { commands, runSteps, stepsFor } from "./workspace.mjs";

const args = process.argv.slice(2);
if (args.length === 1 && args[0] === "--help") {
  console.log(`Workspace commands:\n${commands.join("\n")}`);
} else if (args.length !== 1) {
  console.error("Usage: node scripts/run.mjs <command|--help>");
  process.exitCode = 1;
} else if (
  args[0] === "test:acceptance" &&
  (process.env.CONVEX_ACCEPTANCE !== "1" ||
    process.env.CONVEX_ACCEPTANCE_DRY_RUN === "1")
) {
  console.log(
    process.env.CONVEX_ACCEPTANCE_DRY_RUN === "1"
      ? "NOT RUN: acceptance dry-run is enabled; no infrastructure will be created."
      : "NOT RUN: live acceptance requires CONVEX_ACCEPTANCE=1 and dedicated credentials.",
  );
} else {
  try {
    runSteps(stepsFor(args[0] ?? ""));
  } catch (error) {
    console.error(error instanceof Error ? error.message : String(error));
    process.exitCode = 1;
  }
}
