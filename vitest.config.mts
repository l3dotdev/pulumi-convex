import { defineConfig } from "vitest/config";

export default defineConfig({
  test: {
    include: ["sdk/nodejs/tests/**/*.test.ts"],
    environment: "node",
    fileParallelism: false,
    maxWorkers: 1,
    coverage: {
      enabled: true,
      provider: "v8",
      include: ["sdk/nodejs/overlays/**/*.ts"],
      exclude: ["**/*.test.ts", "**/*.d.ts"],
      reportsDirectory: "coverage/sdk",
      reporter: ["text", "json-summary"],
      thresholds: { lines: 95, statements: 95, functions: 95, branches: 95 },
    },
  },
});
