import assert from "node:assert/strict";
import { existsSync, readFileSync, readdirSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import test from "node:test";
import { root } from "./workspace.mjs";

/** @param {string} directory @returns {string[]} */
function markdown(directory) {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    if (["node_modules", "bin", "coverage", "dist"].includes(entry.name))
      return [];
    const path = join(directory, entry.name);
    return entry.isDirectory()
      ? markdown(path)
      : entry.isFile() && path.endsWith(".md")
        ? [path]
        : [];
  });
}

test("public/contributor Markdown links resolve within the delivered source tree", () => {
  const files = [
    join(root, "README.md"),
    join(root, "sdk/nodejs/README.md"),
    ...markdown(join(root, "docs")),
    ...markdown(join(root, "examples")),
  ];
  for (const file of files) {
    for (const match of readFileSync(file, "utf8").matchAll(
      /\[[^\]]*\]\(([^)\s]+)(?:\s+"[^"]*")?\)/g,
    )) {
      const target = match[1] ?? "";
      if (/^(?:[a-z]+:|#)/i.test(target)) continue;
      const local = decodeURIComponent(target.split("#")[0] ?? "");
      assert.ok(
        existsSync(resolve(dirname(file), local)),
        `${file}: missing linked path ${local}`,
      );
    }
  }
});
