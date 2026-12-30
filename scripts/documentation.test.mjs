import assert from "node:assert/strict";
import { existsSync, readFileSync, readdirSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import test from "node:test";
import ts from "typescript";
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
    ...markdown(join(root, "provider")),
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

test("README TypeScript quick starts compile without executing resources", () => {
  for (const relative of ["README.md", "sdk/nodejs/README.md"]) {
    const text = readFileSync(join(root, relative), "utf8");
    const snippets = [...text.matchAll(/^```ts\s*\r?\n([\s\S]*?)^```/gm)];
    assert.ok(snippets.length, `${relative}: missing TypeScript quick start`);
    for (const [index, snippet] of snippets.entries()) {
      // A virtual consumer uses the SDK test workspace's real package links.
      // No files are written and no Pulumi program or subprocess is executed.
      const file = join(root, "sdk/nodejs/tests", `readme-${index}.ts`);
      const source = snippet[1] ?? "";
      const options = {
        strict: true,
        noEmit: true,
        skipLibCheck: true,
        target: ts.ScriptTarget.ES2022,
        module: ts.ModuleKind.NodeNext,
        moduleResolution: ts.ModuleResolutionKind.NodeNext,
      };
      const host = ts.createCompilerHost(options);
      const originalSource = host.getSourceFile.bind(host);
      const originalExists = host.fileExists.bind(host);
      host.fileExists = (name) =>
        resolve(name) === file || originalExists(name);
      host.getSourceFile = (name, version, onError, createNew) =>
        resolve(name) === file
          ? ts.createSourceFile(name, source, version, true)
          : originalSource(name, version, onError, createNew);
      const program = ts.createProgram([file], options, host);
      const errors = ts
        .getPreEmitDiagnostics(program)
        .filter(
          (diagnostic) => diagnostic.category === ts.DiagnosticCategory.Error,
        );
      assert.deepEqual(
        errors.map((diagnostic) =>
          ts.flattenDiagnosticMessageText(diagnostic.messageText, "\n"),
        ),
        [],
        `${relative}: quick-start types must match the public SDK`,
      );
    }
  }
});
