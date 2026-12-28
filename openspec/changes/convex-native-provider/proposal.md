# Proposal

## Why

Convex applications need a first-class Pulumi package that manages their infrastructure and pushes backend code without relying on ad hoc scripts. A native provider can combine management-resource reconciliation with explicit CLI-based code deployment while exposing an idiomatic TypeScript SDK.

## What Changes

- Implement a native Go provider using `pulumi-go-provider`, calling the Convex Management API directly without a dependency on `@convex-dev/platform`.
- Pin the upstream OpenAPI document, generate a Go HTTP client from a reviewed normalized copy, and maintain an operation inventory covering the current 54 operations.
- Model durable objects as reconciled resources, reads as functions, and non-CRUD mutations as explicitly triggered operation resources. Document privileged access and API limitations rather than inventing missing lifecycle behavior.
- Add a separate `CodeDeployment` resource that runs the application's locally installed Convex CLI from a checked-out local/CI workspace, tracks source changes, and pushes functions, schema, indexes, and components without owning the backend's deletion.
- Add opt-in `dryRunOnPreview` validation, defaulting to false, using tested CLI dry-run behavior with target, credential, filesystem, and integration-side-effect safeguards. Unknown preview prerequisites produce a visible skip rather than provisioning infrastructure.
- Publish only the TypeScript consumer SDK as `@l3dev/pulumi-convex`; defer other consumer languages.
- Use the agreed top-level layout: `examples/`, `provider/`, and `sdk/nodejs/`.
- Add comprehensive unit, HTTP-contract, CLI-process, protocol, real-engine, acceptance, and packaging tests, preventing deployment/provisioning mutations during preview while allowing explicitly enabled CLI evaluation and keeping diagnostics secret-safe.
- Retain pnpm; use Oxlint, TypeScript checking, and Prettier for handwritten TypeScript, and `gofmt`, `go vet`, and golangci-lint for Go.

## Capabilities

### New Capabilities

- `management-api`: Direct authenticated HTTP access, API-contract generation, error handling, safe retries, pagination, and complete operation accounting.
- `project-deployments`: Reconciled projects and cloud deployments, stable identity, import/refresh, safe updates, replacement, and transfer behavior.
- `deployment-configuration`: Custom domains and per-project default environment variables, including asynchronous verification and propagation semantics.
- `access-control`: Deploy keys, preview keys, personal/team access tokens, and custom roles with explicit ownership, secret, rotation, and import rules.
- `management-operations`: Read-only discovery functions and explicitly triggered recovery, invitation, member-role, validation, token-minting, and restricted team-creation operations.
- `code-deployment`: Workspace-based backend code deployment, change fingerprints, safe CLI execution, last-applied release state, and optional dry-run validation during preview.
- `typescript-sdk`: Schema-generated TypeScript package, consistent provider configuration, examples, plugin installation, and versioned distribution.
- `provider-verification`: Automated lifecycle, API-contract, security, compatibility, formatting, linting, and release-quality checks.

### Modified Capabilities

None. The repository currently has no implemented provider, consumer SDK, or existing capability specifications.

## Impact

- `provider/` will contain the Go module, API snapshots, normalization/code generation, schema generation, lifecycle implementations, a controlled CLI runner, and provider tests.
- `sdk/nodejs/` will contain the generated TypeScript SDK and consumer tests; `examples/` will contain runnable TypeScript programs.
- The existing root package manifest will become workspace orchestration; the public package identity will belong to `sdk/nodejs/`. No existing published API compatibility is assumed.
- New dependencies include the Pulumi Go provider framework, a pinned Go OpenAPI client generator, Pulumi SDK tooling, Oxlint, Prettier, TypeScript, and test tooling.
- Code deployment additionally requires a compatible Node.js runtime and an already installed, locked application-local `convex` package on the provider execution host. The SDK will not install or download the CLI implicitly; infrastructure-only use remains independent of it.
- Live acceptance tests require explicitly supplied Convex credentials and a dedicated test team; they may create billable infrastructure.
- Out of scope: Python/Go consumer SDK publication, dynamic/Terraform-bridged providers, reimplementing Convex bundling/push protocols, portable source archives or remote build services, frontend build hooks, post-deploy functions/data migrations, automatic code/data rollback, general deployment-local API resources, DNS-provider ownership, and recreating restricted Convex functionality through undocumented endpoints.
