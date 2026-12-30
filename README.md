# Pulumi Convex

A native Go Pulumi provider with a TypeScript consumer SDK published, when ready,
as `@l3dev/pulumi-convex`.

**Status: implementation in progress.** The workspace, native plugin bootstrap,
pinned API/client generation, tested HTTP adapter, provider configuration, and
Project, cloud Deployment, CustomDomain, and DefaultEnvironmentVariable resources
are implemented. Unit/protocol and real-engine tests cover lifecycle,
convergence, drift, import, settings, transfer, replacement, asynchronous domain
metadata, and secret checkpoint storage. Current TypeScript bindings and
fixture-previewed infrastructure/configuration/import examples are generated.
DeployKey and PreviewDeployKey also have shared ownership safeguards,
unit/protocol coverage, and baseline lifecycle/rotation/import engine tests.
Credential acceptance cases are separately gated and have not been live-run.
PersonalAccessToken and TeamAccessToken also have unit/protocol coverage,
generated bindings, and baseline lifecycle/expiration/rotation/import engine
tests with encrypted checkpoint assertions.
All four credential families also have ambiguous-rotation engine regression
tests retaining old state without replay or guessed revocation.
CustomRole has stable scoped identity, typed creation/update responses,
paginated import, explicit permission semantics, and unit/protocol/engine
safeguards. Its example previews without writes; gated acceptance is not run.
Fourteen project/deployment discovery functions now have typed selectors,
single-page pagination, exact string IDs, and cloud/local variants. The
[discovery example](examples/discovery/README.md) exercises ordinary/Output
queries through the engine with explicit provider routing and zero API writes.
Eight credential/configuration queries also have metadata-only token results,
secret default values, and ordinary/Output SDK engine coverage. See
[configuration discovery](examples/configuration-discovery/README.md) for the
plain-Promise secrecy caveat and independent token-details provider.
Member, pending-invitation, and audit queries complete all twenty-five pinned
GET registrations with explicit access/filtering limits and secret-sensitive
results. Triggered mutations use separate historical operation receipts.
The shared [operation receipt lifecycle](docs/operation-receipts.md) now has
protocol and private-plugin engine coverage, including non-replay after
uncertain creates/replacements.
`operations.ProjectRecovery` and `operations.DeploymentRecovery` now provide
explicit recovery receipts with supported confirmation reads. Their fixtures
verify seven-day window rejection and no fallback creation or settings repair;
see [recovery limitations](docs/recovery.md). Live recovery remains not run.
Membership actions, domain revalidation and local AI tokens also have offline
protocol/engine coverage; see [the operations example](examples/operations/README.md).
Team creation remains [restricted and disabled](docs/restricted-team-creation.md).
`CodeDeployment` now provides isolated installed-workspace releases and optional
preview validation; [the code example](examples/code-deployment/README.md)
documents unknown-key skips and safety limits. Exact CLI 1.52.0 compatibility
fixtures cover existing prod/dev/preview/custom targets.
[Scoped live testing](docs/live-verification.md) passed project and default-variable
and base-code cases; a separate code/dry-run attempt failed at the free account's
Pro-only audit check and cleaned up its resources. These are scoped live
protocol/API/CLI results, not a live engine or complete preview-safety pass.
The generated SDK has strict consumer/Vitest tests and passed an
isolated offline pnpm tarball install. Native plugin distribution and final
release checks remain pending. Do not publish.

See the [generated support matrix](docs/support.generated.md) and
[candidate/release evidence](docs/release.md) for exact verified boundaries,
not-run live/platform cases and the remaining distribution inputs.

## Repository layout

| Path          | Responsibility                                             |
| ------------- | ---------------------------------------------------------- |
| `provider/`   | Go implementation, schema, API tooling, and provider tests |
| `sdk/nodejs/` | TypeScript consumer SDK, handwritten tests, and overlays   |
| `examples/`   | TypeScript consumer programs                               |
| `scripts/`    | Portable workspace orchestration and its tests             |
| `docs/`       | Contributor and package documentation                      |

The repository root is a private pnpm workspace, not the published SDK.

## Development

See [contributor setup](docs/development.md) and [quality checks](docs/quality.md).
Ordinary verification does not require Convex credentials or create infrastructure.

The implementation contract and tracked work are in
[`openspec/changes/convex-native-provider/`](openspec/changes/convex-native-provider/).
