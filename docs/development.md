# Contributor setup

## Prerequisites

- Node.js >=22.12.0; the tooling is tested with Node.js 24.15.0.
- pnpm 10.24.0, selected by the root `packageManager` field.
- Go >=1.26.6, as required by the pinned provider framework. The current build
  is tested with Go 1.27.5.
- Pulumi CLI for plugin/schema generation and engine tests. Bootstrap checks
  currently use Pulumi 3.272.0.
- Docker is optional for running portable-tooling tests on Linux from Windows.

Go normally belongs on PATH. On Windows, the workspace runner also detects
`%ProgramFiles%\Go\bin\go.exe`. Set `GO_BINARY`, `GOFMT_BINARY`, or `PULUMI_BINARY`
to override tool paths explicitly; scripts do not modify global settings.

## Setup from a clean checkout

Run from the repository root:

```sh
pnpm install --frozen-lockfile
pnpm deps:go
pnpm build
pnpm typecheck
pnpm test
pnpm lint
pnpm format:check
```

Dependency installation and first use of pinned Go tooling need package-network
access. Tests themselves use local subprocesses/fixtures, not Convex credentials.
The Go module pins `pulumi-go-provider` v1.8.1 and its dependency checksums.
golangci-lint is invoked at v2.16.0 without requiring a global installation.
Node tool versions are pinned in `package.json` and `pnpm-lock.yaml`.
`pnpm deps:go` also prepares the pinned generation tool dependencies so read-only
API checks can disable dependency fetching.

`pnpm build` writes the native executable into `provider/bin/`, with `.exe` on
Windows. Its `--version` argument prints the candidate version. The subprocess
test also verifies Pulumi's real `GetPluginInfo` RPC and port handshake.
It also compiles the current Node.js SDK into ignored `sdk/nodejs/bin/` and
copies its version metadata beside the compiled generated utilities.
The bootstrap deliberately does not register fake resources.
Project, Deployment, CustomDomain, and DefaultEnvironmentVariable have unit,
protocol, and real-engine fixture coverage. Selected project/default-variable
live cases and the separately authorized base-code lifecycle passed; the
audit-dependent code/dry-run attempt failed on the free account and cleaned up.
See [scoped live results](live-verification.md).
Generated-SDK TypeScript examples cover
infrastructure plus configuration/import previews against fixtures.
DeployKey and PreviewDeployKey are registered with shared ownership safeguards,
unit/protocol fixtures, secret outputs, and lifecycle/expiration/rotation/import
engine tests. Credential acceptance cases are present behind separate
credential/privileged/account opt-ins; no live credential results are claimed.
PersonalAccessToken has PAT-only unit/protocol fixtures, paginated metadata
correlation, retained secret outputs, and user-scoped import safeguards.
TeamAccessToken adds typed 201 decoding, member-scoped metadata correlation,
context restrictions, and operation-specific OAuth/active-identity checks.
Both access-token resources also have engine lifecycle, expired
metadata-only import, expiration/rotation ordering, encrypted checkpoint, and
unchanged-trigger tests. The four-credential failure matrix proves old encrypted
state survives ambiguous replacements without replay or guessed revocation.
CustomRole has typed 201 creation, paginated scoped import, in-place stable-ID
updates, explicit action-list/wildcard semantics, and protocol/engine rejection
and uncertain-update cases. Its role-definition example compiles and has
creation/import fixture previews. The privileged role acceptance case is
separately gated and has not been live-run.
The first fourteen [discovery functions](discovery.md) have protocol fixtures
and generated Promise/Output bindings. Their exact public-SDK example runs
preview/apply/no-op/destroy through the engine without Management API writes.
Triggered operations and code deployment are also implemented. Final native
distribution and release evidence remain tracked; offline checks are not live
verification.
All twenty-five pinned GETs now have registered ordinary/Output functions,
protocol coverage, and public-SDK engine coverage. Sensitive query results
require the documented Promise wrapping or Output form. The generated
[query API reference](queries.generated.md) links schemas, auth restrictions,
and offline evidence; its checker rejects mapping/evidence/documentation gaps.
The shared [operation receipt controller](operation-receipts.md) has protocol
and real-engine tests through a test-only plugin. It adds no synthetic public
resource or generic HTTP escape hatch. Concrete operation families have
their own protocol/engine fixtures.
Public project/deployment recovery receipts are now registered in the
`operations` module with generated bindings and production-plugin engine cases.
Generated `sdk/nodejs/operations/*.ts`
is excluded from handwritten lint/format rules, but still compiled and checked
for deterministic generation.

Membership/domain/local-AI families are now implemented as receipts; restricted
team creation remains unconditionally guarded. The
[operation example](../examples/operations/README.md) selects one reviewed action
at a time. [Code workspace prerequisites](code-workspaces.md) cover local CLI
resolution and declared fingerprints.
Code lifecycles, isolated process cancellation, preview policy, and pinned CLI
fixtures are now implemented; see [code deployment](code-deployment.md).

## Commands and implementation status

| Command                       | Behavior                                                       |
| ----------------------------- | -------------------------------------------------------------- |
| `pnpm build`                  | Build the native plugin and current Node.js SDK                |
| `pnpm deps:go`                | Download pinned Go/tool dependencies during setup              |
| `pnpm lint`                   | Oxlint, Go vet, pinned golangci-lint                           |
| `pnpm typecheck`              | Compile generated SDK, strictly check handwritten TS           |
| `pnpm format:check`           | Read-only Prettier and gofmt checks                            |
| `pnpm format`                 | Explicitly format handwritten files                            |
| `pnpm test`                   | Tooling, contract, HTTP adapter, and Go protocol tests         |
| `pnpm contract:check`         | Offline provenance and operation-accounting checks             |
| `pnpm contract:refresh`       | Explicit upstream refresh and API regeneration                 |
| `pnpm generate:api`           | Regenerate normalized contract and typed Go client             |
| `pnpm generate:api:check`     | Read-only normalized contract and Go client checks             |
| `pnpm generate:schema`        | Generate the currently registered inferred schema              |
| `pnpm generate:schema:check`  | Read-only inferred schema comparison                           |
| `pnpm generate:sdk`           | Generate current Node.js SDK using module-pinned Go tooling    |
| `pnpm generate:sdk:check`     | Read-only current Node.js SDK comparison                       |
| `pnpm generate:queries`       | Generate query API docs from schema and GET evidence           |
| `pnpm generate:queries:check` | Read-only GET registration/evidence/docs verification          |
| `pnpm generate`               | Regenerate API, schema, query docs, and current Node.js SDK    |
| `pnpm generate:check`         | Read-only API/schema/SDK/query/code-doc comparisons            |
| `pnpm test:engine`            | Real-engine fixture suite with a local plugin/backend          |
| `pnpm test:acceptance`        | Gated live resource cases; default NOT RUN                     |
| `pnpm test:cli`               | Pinned raw CLI/preflight and installed-pnpm staging fixtures   |
| `pnpm test:sdk`               | Vitest consumer bindings/secrets and applicable coverage       |
| `pnpm test:coverage`          | Non-vacuous 90% aggregate handwritten Go statement coverage    |
| `pnpm test:race`              | cgo race checks for concurrency-sensitive packages             |
| `pnpm pack:check`             | External offline pnpm tarball/runtime/declaration checks       |
| `pnpm build:artifacts`        | Five versioned candidate native archives/checksums; no publish |
| `pnpm generate:support:check` | Read-only management/CLI support evidence and matrix check     |

Commands whose required implementation/artifacts are missing fail with an
actionable error instead of returning a false successful check. Generation
checks compare without repairing source; packing uses an external temporary
consumer and never publishes. Passing package checks does not establish native
plugin acquisition or release readiness.

Node.js generation preserves unrelated handwritten paths. Resource bindings and
dependency/version/plugin metadata come from the inferred schema. The SDK tool
adds only fixed source-package entrypoints, package file selection, and npm
access policy. It refuses external provider-schema loading. Handwritten consumer
tests and overlays survive generation; deterministic checks and isolated package
tests cover the current public surface.
Generated `tsconfig.json` is excluded from handwritten formatting, but is
compiled and compared by the scoped generation check.

CI installs the exact native Pulumi CLI in an explicit setup step using reviewed
upstream archive checksums, validates the executable architecture and version,
and exports its absolute path. Local tests still require an installed CLI and
never download it. Packed-consumer checks derive a standalone frozen lockfile
from the reviewed workspace registry graph and the actual SDK tarball integrity;
their offline install uses an empty registry metadata cache.

Distribution identity and the candidate-only artifact workflow are documented
in [release readiness](release.md). `pnpm pack:candidate` requires matching
previously built native artifacts. `pnpm test:plugin:consumer` uses the external
packed SDK and an empty plugin home, with only the configured download host
redirected to a loopback fixture; it never fetches unpublished GitHub assets.

## Offline and live verification

Do not provide Convex credentials to ordinary unit, tooling, or fixture-engine
tests. `pnpm test:acceptance` prints **NOT RUN** unless `CONVEX_ACCEPTANCE=1`.
That flag is only an opt-in gate, not authorization on its own.

Live suites additionally require dedicated-team credentials and unique
run ownership. Privileged token/member/role/recovery tests need separate explicit
authorization. Never run live tests against production or expose live credentials
to untrusted pull-request code. Publication and release tagging are separate,
explicitly authorized operations.

## Linux command portability smoke test

From Windows Git Bash with Docker available:

```sh
MSYS_NO_PATHCONV=1 docker run --rm --network none \
  --mount "type=bind,source=$(pwd -W),target=/workspace,readonly" \
  --workdir /workspace node:24.15.0-alpine \
  node --test scripts/workspace.test.mjs
```

The container runs only dependency-free command-dispatch tests and cannot contact
Convex. The Windows suite runs all tooling checks using the workspace-installed
dependencies. Other platforms can run `node --test scripts/workspace.test.mjs`
directly with their Node.js runtime.

## Generation boundaries

The native provider owns the schema. `sdk/nodejs/` is its sole initially published
language binding; keep handwritten tests and overlays separate from generated
files. The raw Management API document must remain byte-identical to its pinned
snapshot. Review contract and generated changes together.

See [quality checks](quality.md) for generated-file exclusions and the deliberate
failure fixtures proving that the configured checks are active.
