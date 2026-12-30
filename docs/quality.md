# Quality checks

- `pnpm lint`: Oxlint, `go vet`, golangci-lint v2.16.0 and actionlint v1.7.12.
  Workflow syntax/context/action validation does not claim optional external
  shellcheck/pyflakes analysis; those unpinned programs are disabled.
- `pnpm typecheck`: TypeScript 5.9.3 strict checking, including handwritten
  JavaScript tooling through `checkJs`.
- `pnpm format:check`: Prettier 3.10.3 and `gofmt`; reports without fixing files.
- `pnpm format`: explicitly formats handwritten files.
- `pnpm test`: tooling tests and Go unit/protocol tests.
- `pnpm test:sdk`: generated-binding consumer behavior and secret tests through
  Vitest 4.0.18, plus the non-vacuous handwritten-overlay coverage policy.
- `pnpm test:coverage`: aggregate 90% handwritten Go statement gate, including
  executable tools/entrypoints; only generated HTTP code and explicit fixture
  packages are excluded. Cross-package instrumentation counts real unit/protocol
  calls rather than relying on SDK mocks.
- `pnpm test:race`: management/code/resources/operations/configuration concurrency
  tests with cgo; unavailable compilers are errors, not successful skips.
- `pnpm generate:check`: read-only API/schema/SDK and generated query/code/support
  documentation checks. Negative fixtures cover stale artifacts, missing
  mappings/evidence, invalid coverage and omitted files.
- `pnpm generate:api:check`: read-only contract normalization and pinned client
  regeneration; deliberate stale-artifact and unmapped-operation fixtures prove
  that the checks fail instead of repairing the checkout.

Oxlint 1.100.0 provides correctness, TypeScript syntax, and configured style
rules. This configuration does **not** claim optional type-aware
`oxlint-tsgolint` rules; type correctness is checked separately with TypeScript.
ESLint is not required.

`scripts/quality.test.mjs` deliberately introduces lint, type, JavaScript
formatting, and Go formatting violations in owned temporary directories and
checks that the corresponding tools detect them. Fixtures do not alter source.

## Generated code

The OpenAPI snapshots, normalized contracts, generated HTTP client, provider
schema, and generated Node.js bindings are not subject to handwritten formatting
rules. The exact exclusions are in `.prettierignore`, `.oxlintrc.json`, and
`.golangci.yml`. Generated root bindings and the generated
`sdk/nodejs/operations/*.ts` module are distinct from handwritten
`sdk/nodejs/tests/` and `sdk/nodejs/overlays/`.

Exclusion from style checks does not exempt generated code from compilation,
deterministic regeneration, or contract checks. Those checks are introduced
alongside generation; their workspace commands fail if the required implementation
is absent. Planning artifacts in `openspec/` are not reformatted incidentally by
the code formatter.

The native CI matrix passed the quality, coverage, CLI, complete engine and
packed-consumer gates without live credentials on all five supported targets at
`f818e7e`. Linux/macOS race checks passed; Windows race checks were not run.
See [native verification evidence](native-verification.md) and
[current release evidence](release.md); these are not live acceptance results.
