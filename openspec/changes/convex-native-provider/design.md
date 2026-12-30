# Design

## Context

See `proposal.md` for motivation and the eight capability specifications for behavioral contracts.

The inspected repository contains only the root package manifest, `.gitattributes`, and OpenSpec scaffolding. There is no implementation, lockfile, test suite, release configuration, or Git remote. The manifest already selects pnpm 10.24.0 and the public name `@l3dev/pulumi-convex`.

Confirmed choices are a native Go implementation, direct Management API access without `@convex-dev/platform`, a TypeScript-only consumer SDK, the `examples/` / `provider/` / `sdk/nodejs/` layout, and Oxlint for TypeScript linting. Code deployment is now in scope through the application's installed Convex CLI in a checked-out workspace, with optional `dryRunOnPreview` validation. Other choices below are proposed implementation defaults, not claims about existing behavior.

The live `https://api.convex.dev/v1/openapi.json` inspected during planning contains 54 operations. Fourteen path-parameter occurrences omit schema/content. Success handling is not uniformly HTTP 200: team creation, team-token creation, and custom-role creation have typed HTTP 201 bodies; transfer returns HTTP 204. An earlier exploratory assumption that those creation bodies were missing was incorrect. Team creation remains integration-only, and its empty security declaration does not establish the actual privileged authentication workflow.

Convex's platform guidance recommends its CLI for code bundling and push orchestration. The inspected published CLI `convex@1.52.0` requires Node.js >=22. Its deploy path supports `--dry-run`, but AuthKit preflight can update credentials/integration configuration before push handling, and dry-run can still contact the backend and generate files. Pulumi docker-build's analogous option is named `buildOnPreview`; this provider uses the clearer `dryRunOnPreview` name and defaults it to false. These are compatibility findings to test, not a guarantee that future CLI versions preserve behavior.

## Goals / Non-Goals

**Goals**

- Separate HTTP contracts, Pulumi lifecycle semantics, and generated consumer code.
- Make all pinned operations traceable to public behavior, documentation, and verification evidence.
- Converge after refresh/import and unchanged updates without leaking credentials or hiding destructive changes.
- Package native executables independently of consumers' Go toolchains.
- Separate backend infrastructure ownership from source-triggered code pushes and preserve honest last-applied release evidence.

**Non-Goals**

- Infer safe ownership, deletion, or retry semantics automatically from OpenAPI verbs.
- Make operation receipts into a transaction system or claim exactly-once execution.
- Publish additional language SDKs merely because the schema can generate them.
- Reimplement Convex bundling or deployment-local push protocols; CLI-owned code deployment is the only addition beyond direct Management API scope.
- Install application dependencies implicitly, run frontend hooks or post-deploy functions, or treat code deployment as a reversible data migration.
- Support remote source archives/build services in the first version or claim that CLI validation is a sandbox for untrusted application code.

## Decisions

### 1. Native Go provider with generated Node.js SDK

Use `pulumi-go-provider` and its inference/middleware facilities for schema, dispatch, secrets, unknowns, cancellation, and in-process protocol tests. Implement lifecycle methods explicitly rather than inheriting default no-op reads/deletes or replacement-on-every-change behavior.

Use provider package name `convex`, with durable resource tokens such as `convex:index:Project` and an `operations` module for visibly non-CRUD resources. Publish only `sdk/nodejs/` as `@l3dev/pulumi-convex`; the root manifest becomes private workspace orchestration. Configure the schema's Node.js package metadata rather than patching generated manifests manually.

Alternatives:

- Dynamic providers have documented import/read and pnpm limitations and do not fit this contract.
- A Terraform bridge would inherit a partial external implementation and add a second lifecycle abstraction.
- A TypeScript native implementation adds protocol boilerplate without a remaining SDK-dependency benefit.

`@pulumi/aws` is a consumer-API reference, not a native architecture template: its implementation is Terraform-bridged. Use the official native provider boilerplate and `pulumi-command` for Go framework/testing reference, without copying their domain semantics.

### 2. Repository boundaries

```text
examples/
  project-deployment/
  explicit-providers/
  configuration/
  credential-rotation/
  management-operations/
  code-deployment/
provider/
  cmd/pulumi-resource-convex/
  internal/
    api/                   # Generated HTTP client
    management/            # Transport, errors, paging, contract adaptation
    resources/             # Reconciled durable objects
    functions/             # Read-only queries
    operations/            # Triggered mutations and receipts
    code/                  # Workspace snapshots, fingerprints, controlled CLI runner
    provider/              # Configuration, registration, schema
    testutil/              # Fake API and fixtures
  api/
    management-openapi.json
    management-openapi.normalized.json
    operations.json
    contract-exceptions.json
  tools/                   # Normalization, codegen, coverage checks
  tests/
    engine/
    acceptance/
    packaging/
  schema.json
  go.mod
sdk/
  nodejs/                  # Generated SDK, handwritten tests/overlays
```

Go unit and HTTP-contract tests live next to their packages. Cross-resource engine and acceptance suites live under `provider/tests/`; TypeScript consumer tests stay under `sdk/nodejs/`. Generated output paths are stable and clean generation must preserve handwritten tests and overlays.

Keep pnpm pinned and use a committed workspace lockfile. Use portable workspace scripts for invoking Go commands and generation; do not make Bash-only wrappers a runtime requirement. Keep dependencies used only by examples out of the public SDK.

### 3. Pinned OpenAPI and typed HTTP adapter

Pin an unmodified upstream document with source URL and retrieval/checksum metadata. Use a pinned `oapi-codegen` tool to generate a Go client from a normalized copy. Commit both contracts, generated client, schema, and Node.js SDK so normal builds do not fetch upstream specifications.

Normalization is a small allowlisted transform: backfill an absent parameter schema only from consistent well-formed occurrences of that parameter or a reviewed explicit correction. Fail on conflicting evidence or an unrecognized invalid shape. Rename generated response wrappers if necessary to avoid collisions with schema component names. Do not mutate the original snapshot or broadly weaken types to get generation to pass.

The handwritten adapter owns authentication, bounded reads, status/body handling, redacted errors, pagination, retry classification, and context propagation. It understands declared 200/201/204 responses and empty bodies. Generated transport models do not become the public Pulumi schema verbatim.

`operations.json` has one entry per method/path with operation ID, public mapping, authentication requirements, retry policy, contract fixture/test references, live-verification status, and restrictions. CI checks set equality against the pinned contract, not a hardcoded count of 54. A deliberate refresh command fetches current upstream data, regenerates artifacts, and exposes the diff for review. Ordinary CI stays pinned/offline.

The initial matrix below assigns every current operation. Restricted or unverified access must remain explicit in the published support matrix; accounting is not equivalent to live verification.

| Method and path | Public mapping |
| --- | --- |
| POST `/teams/{team_id}/create_project` | `Project` create |
| GET `/projects/{project_id}` | `Project` read, `getProject` |
| PATCH `/projects/{project_id}` | `Project` update |
| GET `/teams/{team_id}/projects` | `listProjects` |
| GET `/teams/{team_id}/list_project_tags` | `listProjectTags` |
| POST `/projects/{project_id}/delete` | `Project` delete |
| POST `/teams/{team_id}/projects/{project_id}/recover` | `operations.ProjectRecovery` |
| GET `/teams/{team_id}/list_deleted_projects` | `listDeletedProjects` |
| GET `/teams/{team_id_or_slug}/projects/{project_slug}` | `getProjectBySlug` |
| GET `/projects/{project_id}/list_deployments` | `listProjectDeployments` |
| GET `/projects/{project_id}/deployment` | `getProjectDeployment` |
| GET `/teams/{team_id_or_slug}/projects/{project_slug}/deployment` | `getProjectDeploymentBySlug` |
| POST `/projects/{project_id}/create_deployment` | `Deployment` create |
| POST `/deployments/{deployment_name}/delete` | `Deployment` delete |
| POST `/teams/{team_id}/deployments/{deployment_name}/recover` | `operations.DeploymentRecovery` |
| GET `/projects/{project_id}/list_deleted_deployments` | `listDeletedDeployments` |
| GET `/deployments/{deployment_name}` | `Deployment` read, `getDeployment` |
| PATCH `/deployments/{deployment_name}` | `Deployment` update |
| POST `/deployments/{deployment_name}/transfer` | Explicitly consented `Deployment.projectId` update |
| GET `/teams/{team_id}/list_deployment_classes` | `listDeploymentClasses` |
| GET `/teams/{team_id}/list_deployment_regions` | `listDeploymentRegions` |
| GET `/teams/{team_id}/list_deployments` | `listTeamDeployments` |
| GET `/teams/{team_id}/list_local_deployments` | `listLocalDeployments` |
| POST `/deployments/{deployment_name}/mint_ai_gateway_jwt` | `operations.LocalAiGatewayToken` |
| POST `/deployments/{deployment_name}/create_deploy_key` | `DeployKey` create |
| GET `/deployments/{deployment_name}/list_deploy_keys` | `DeployKey` read, `listDeployKeys` |
| POST `/deployments/{deployment_name}/delete_deploy_key` | `DeployKey` delete |
| POST `/projects/{project_id}/create_preview_deploy_key` | `PreviewDeployKey` create |
| GET `/projects/{project_id}/list_preview_deploy_keys` | `PreviewDeployKey` read, `listPreviewDeployKeys` |
| POST `/projects/{project_id}/delete_preview_deploy_key` | `PreviewDeployKey` delete |
| GET `/list_personal_access_tokens` | `PersonalAccessToken` read, `listPersonalAccessTokens` |
| POST `/create_personal_access_token` | `PersonalAccessToken` create |
| POST `/delete_personal_access_token` | `PersonalAccessToken` delete |
| GET `/teams/{team_id}/list_access_tokens` | `TeamAccessToken` read, `listTeamAccessTokens` |
| POST `/teams/{team_id}/delete_access_token` | `TeamAccessToken` delete |
| GET `/token_details` | `getTokenDetails` |
| POST `/teams/{team_id}/create_access_token` | `TeamAccessToken` create; typed 201 response |
| POST `/deployments/{deployment_name}/create_custom_domain` | `CustomDomain` create |
| POST `/deployments/{deployment_name}/delete_custom_domain` | `CustomDomain` delete |
| GET `/deployments/{deployment_name}/custom_domains` | `CustomDomain` read, `listCustomDomains` |
| POST `/deployments/{deployment_name}/validate_custom_domains` | `operations.CustomDomainValidation` |
| GET `/teams/{team_id}/list_members` | `listTeamMembers` |
| POST `/teams/create_team` | Restricted `operations.TeamCreation`; typed 201 response |
| GET `/teams/{team_id}/list_audit_log_events` | `listAuditLogEvents` |
| POST `/teams/{team_id}/invite_team_member` | `operations.TeamInvitation` |
| GET `/teams/{team_id}/list_pending_invites` | `listPendingTeamInvites` |
| POST `/teams/{team_id}/cancel_team_member_invite` | `operations.TeamInvitationCancellation` |
| POST `/teams/{team_id}/update_team_member_role` | `operations.TeamMemberRoleChange` |
| GET `/projects/{project_id}/list_default_environment_variables` | `DefaultEnvironmentVariable` read, `listDefaultEnvironmentVariables` |
| POST `/projects/{project_id}/update_default_environment_variables` | `DefaultEnvironmentVariable` create/update/delete |
| POST `/teams/{team_id}/create_custom_role` | `CustomRole` create; typed 201 response |
| GET `/teams/{team_id}/list_custom_roles` | `CustomRole` read, `listCustomRoles` |
| POST `/teams/{team_id}/update_custom_role` | `CustomRole` update |
| POST `/teams/{team_id}/delete_custom_role` | `CustomRole` delete |

### 4. Per-provider configuration and transport safety

Configuration uses explicit values first, then documented environment defaults: secret `accessToken` / `CONVEX_ACCESS_TOKEN`; `endpoint` defaults to `https://api.convex.dev/v1`; optional team ID is a convenience default, not a global tenancy assumption. Expose bounded retry/timeouts and a clearly named insecure-development opt-in for fixture servers.

Keep clients on provider-instance configuration, never globals. Validate URL shape, require HTTPS outside explicit development mode, and reject cross-origin redirects rather than forwarding bearer credentials. Read error bodies with limits and redact them by construction: diagnostics identify operation/status/API error code and safe request identifiers, not raw request/response data.

Accept unknown configuration during preview without forcing token discovery. Do not universally call `token_details` as credential validation: its declared result variants do not guarantee support for every permitted credential family. API authorization remains authoritative, and local credential-kind declarations are not proof of remote privilege.

Use contexts for all requests, backoff waits, and polling. Retry safe reads and individually established idempotent operations with bounded jitter and valid Retry-After guidance. Do not blanket-retry all POSTs or 5xx responses. Expose retry safety per operation in the manifest. Constrain concurrency around same-scope writes where verified conflicts require it; do not serialize the entire provider unnecessarily.

### 5. Domain-specific lifecycle and state

Do not mirror API response objects directly into desired input state. Preserve which fields are managed, keep volatile outputs such as last-used times out of diffs, and distinguish an authoritative missing object from forbidden access or incomplete pagination.

| Resource | Identity/import form | Update policy |
| --- | --- | --- |
| `Project` | Decimal project ID | Name, slug, tags in place; team move unsupported |
| `Deployment` | Cloud deployment name | Supported settings in place; consented same-team transfer; region replacement |
| `CustomDomain` | Versioned composite deployment/destination/domain | Identity changes replace |
| `DefaultEnvironmentVariable` | Versioned composite project/type/name | Value in place; identity changes replace |
| `DeployKey` | Scoped deployment/token metadata ID | Replace on permission, expiry, name, or rotation-trigger changes |
| `PreviewDeployKey` | Scoped project/token metadata ID | Replace on immutable input or rotation-trigger changes |
| `PersonalAccessToken` | User-visible token metadata ID | Replace on immutable input or rotation-trigger changes |
| `TeamAccessToken` | Scoped team/token metadata ID | Replace on immutable input or rotation-trigger changes |
| `CustomRole` | Scoped team/role ID | Name, description, statements in place |
| `CodeDeployment` | Provider-owned release receipt scoped to target and logical resource | Source-triggered pushes in place; target changes replace only the receipt |

Finalize and document a versioned, escaped composite-ID codec before resources are released; never put token secrets or variable values in IDs. API integer IDs use Go integer parsing and bounds checks. Public API IDs use strings, avoiding JavaScript integer precision loss. Timestamps remain numeric only within the verified safe range.

Project create omits deployment options. A user-supplied project slug that is not accepted by create is applied with PATCH after a stable project ID exists; report partial state if that step fails. Deployment create/patch/read sequences similarly retain a known remote identity on partial failure instead of orphaning it or blindly recreating it.

Cloud deployment outputs use the API-returned `deploymentUrl`, not a hardcoded US hostname. Local records remain discriminated query results and are rejected as cloud-resource imports.

For tri-state deployment settings, expose schema-friendly modes rather than depending on nullable Pulumi inputs: optional boolean override modes `default`, `enabled`, `disabled`; optional expiration configuration with `at` plus timestamp or `never`. Omission means unmanaged/preserve; `default` or `never` sends the appropriate explicit API null. Validate mode/value exclusivity, preserve unknowns, and compare normalized desired modes against authoritative state without oscillation. Defaulted remote values alone do not imply ownership.

Deployment `projectId` changes require an explicit `allowProjectTransfer` flag, verified same-team destination, and permissions. This is the only managed transfer owner; no separate deployment-transfer operation can compete with it. After transfer, read the same deployment name and checkpoint the new project. Other update steps that fail after transfer return partial state with the new association.

Replacement policy is resource-specific. Prefer create-before-delete where names/defaults permit coexistence; when a default deployment or unique domain/reference cannot coexist, declare delete-before-replace with a clear preview or fail validation when ordering cannot be made safe. Never use replacement as a silent fallback for a rejected transfer.

Default-variable resources own one tuple. Read with deployment-type filtering or split coalesced responses. Upsert/delete only the tuple; default `applyToExistingDeployments` to false. When opted in, submission is asynchronous and not a promise of complete propagation. Deleting a project/default variable can have wider remote effects; documentation must distinguish those effects from Pulumi graph ownership.

For default-variable resource lookup, use the declared exact-name and deployment-type filters and require `pagination.hasMore` to be false. Despite its paginated response wrapper, the pinned operation declares no cursor/limit request controls. Official dashboard code also rejects unexpected pagination, while the official CLI uses filtered single-response lookup. Record this source-level evidence in `provider/api/evidence/default-variable-pagination.md`; it is not live verification. Do not add an invented cursor parameter or broaden normalization. Unexpected incomplete pagination fails safely without accepting an incomplete value or reporting absence. This operation-specific policy does not weaken supported cursor traversal for other resources.

### 6. Credential ownership and security

Secrets are marked in inferred schema and runtime property handling, including function results containing environment values. Preserve one-time outputs from prior state during refresh; metadata-only imports leave secret outputs absent, not a placeholder that looks usable. The state backend's encryption and access policy remain the consumer's responsibility.

Use stable metadata IDs for state but only documented selectors for delete. Convex deletion endpoints can accept names/secrets rather than listed metadata IDs. Prefer the stored owned secret when accepted; otherwise resolve the exact metadata ID to a unique current name within the documented listing scope. If a name is ambiguous or visibility cannot prove the target, refuse deletion. Generate unique default credential names, verify explicit-name uniqueness, and never revoke a guessed token after an uncertain create.

Add an explicit credential-context declaration for managed deploy-key creation. Require a supported non-OAuth context; reject OAuth/unknown contexts for independently owned deploy keys because OAuth can reuse its granted token. Do not infer OAuth independence from the `teamToken` / `projectToken` detail variant alone. Record this limitation in examples and the support matrix instead of promising reversible ownership.

Compare the target secret and any established token identity with the active provider credential before deletion. Guard against self-revocation when identifiable; document that this cannot prove all external aliases and requires an independently managed bootstrap token. Member-scoped token listing is not global absence.

`rotationTrigger` is an explicit replace-causing input. New generated names permit create-before-delete where supported; fixed colliding names need verified destructive ordering or an actionable rejection. Test secret retention, metadata-only import, expired credentials, duplicate names, active-token deletion, and OAuth rejection.

Custom-role creation decodes the declared 201 `CustomRoleResponse`; team-token creation decodes the declared 201 token response and correlates metadata through supported reads. Role-in-use errors never trigger implicit reassignment.

### 7. Read functions and explicit operation receipts

Register typed read functions for every GET mapping, preserving API-supported selectors and page controls. Where an operation exposes verified continuation request controls, public list functions return one page and its cursor, and resource lookup helpers exhaust pages safely with repeated-cursor protection. A response cursor alone is not evidence of a supported continuation request. Operations without verified continuation request controls, including the current default-variable listing, fail safely on unexpected incomplete pagination rather than inventing parameters or claiming complete results. Do not invent cross-page guarantees the API does not provide.

Non-CRUD mutations use separate operation resource types in the `operations` module, not ordinary invokes. Each requires `executionKey`; all action arguments and the key are replace-causing. Create performs the action only outside preview; successful outputs include a receipt ID, safe target metadata, and outcome. Read preserves the historical receipt, and delete is explicitly local/no-op remotely. Receipt import is rejected with guidance because no remote receipt service exists. There is no generic arbitrary-URL or arbitrary-method action escape hatch.

No action is automatically undone: deleting an invitation receipt does not cancel the invitation, deleting a recovery receipt does not delete infrastructure, and deleting a role-change receipt does not restore prior permissions. A changed execution key intentionally requests another action. No-op apply/refresh must not recreate accepted invitations or reissue tokens.

After an ambiguous request, stop without automatic replay and return partial receipt state with unknown outcome where the framework permits. Report that a process/checkpoint failure can still lose receipt evidence; operators inspect remote state before a new explicit execution. Never claim exactly-once behavior.

The local AI gateway token remains a secret receipt output, not an automatically renewed credential. Its ephemeral nature makes it unsuitable as a permanent stack integration secret. Preview and refresh never mint it.

Restricted team creation additionally requires an acknowledgment input. Before enabling its executable path, verify the approved integration authentication workflow; an empty OpenAPI security array is not permission to bypass access controls or evidence that anonymous calls work. The support matrix can report restricted/unverified rather than claim unavailable live evidence.

### 8. Workspace code deployment and optional preview validation

Register `convex:index:CodeDeployment` as a separate resource, not an extra create option on `Deployment` and not an ordinary mutating invoke. The graph is `Project -> Deployment -> DeployKey -> CodeDeployment`, with explicit additional dependencies for required configuration. Prefer the already managed deployment-specific key rather than minting hidden temporary credentials. The resource owns the last applied release receipt, not the backend or application data.

Alternatives considered:

- A Node.js component wrapping `@pulumi/command` is initially shorter, but leaves targeting, preview semantics, environment redaction, cancellation, and source consistency split between wrapper and shell commands.
- Reimplementing the CLI's private push endpoints would duplicate bundling, components, schema validation, and protocol maintenance that Convex recommends delegating.
- Accepting portable archives would add dependency installation and reproducible build distribution to the first version; use an already installed local/CI workspace instead.

#### Public inputs and execution prerequisites

Expose `deploymentName`, secret `deployKey`, `workingDirectory`, an optional explicit `workspaceRoot`, declared source include/exclude/additional paths, `redeployTrigger`, typed typecheck/codegen settings, optional audit message, narrowly typed destructive-change acknowledgments, and `dryRunOnPreview` (default false). If caller-supplied environment values are supported, make that map secret and reserve authentication/target variables for the runner.

The provider host must have the checked-out workspace, its installed dependencies, and compatible Node.js. Resolve `convex/package.json` and its declared CLI JavaScript entry point from the application workspace, respecting pnpm links; read the resolved package version. Execute `node <resolved-entrypoint> ...` with argument arrays instead of shell interpolation, npx, pnpm dlx, global binaries, or implicit installation. Verify the package's Node engine and the provider's tested CLI compatibility policy. Management-only resources remain usable without this runtime.

The initial compatibility baseline includes the inspected `1.52.0` behavior; implementation must test the exact pinned version before declaring it supported. Application lockfiles choose the installed CLI version rather than the SDK silently shipping a competing CLI. Unsupported runtime/CLI combinations receive actionable diagnostics, not automatic package upgrades.

#### Workspace snapshots and change fingerprints

Compute a deterministic source fingerprint during local input normalization so content changes are visible even when the directory path is unchanged. Check/Diff can inspect files and metadata, but never run a deployment or remote validation subprocess. Include relative paths and bytes for declared sources, functions/schema/routes/component configuration, `convex.json`, applicable TypeScript configuration, manifests/lockfiles, resolved CLI version, and declared imported workspace packages. Include deployment-affecting settings in the effective release fingerprint.

For omitted/empty source includes, derive the literal functions directory from the application's captured `convex.json` bytes before walking sources, so selection, hashing and staging use the same configuration. Match the pinned CLI's `convex/` default, including its `src/convex/` fallback for `react-scripts` apps only when `convex.json` is absent. Normalize `./` and trailing slashes; reject malformed configs, non-string/empty paths, application escapes and excluded directories without logging contents. Never treat `"functions"` as a glob. Nonempty includes retain explicit override semantics; required config tracking, additional workspace roots, exclusions and link boundaries remain unchanged.

Exclude `.git`, caches, generated outputs such as `convex/_generated`, and `node_modules` bytes from ordinary source hashing. Include dependency manifests/locks and tracked local package sources instead. Do not include secret env files in a public digest; secret-derived execution settings must remain encrypted/secret or be tracked separately without publishing their hashes. Credential rotation and `dryRunOnPreview` changes do not change the effective release fingerprint. An explicit redeploy trigger intentionally requests another push.

Document the tracking boundary: monorepo imports outside the app must be inside the declared workspace/source roots. Do not promise detection of undeclared files, arbitrary code-loaded inputs, or manually modified untracked installed dependencies. Validate deterministic ordering, platform-neutral relative paths, escaping, exclusions, and declared symlink boundaries.

Create an isolated execution copy of the declared workspace preserving its relative app/package layout and installed dependency resolution. Keep installed dependency stores read-only where practical, and test pnpm workspace imports and filesystem paths with spaces on Windows. Generated bindings, caches, and any temporary env file belong to that execution copy, not the user's checkout. If staging cannot preserve the declared dependency graph, fail clearly rather than silently modifying the source checkout.

Do not copy ambient env files or saved Convex login state into targeting configuration. Inject only the explicit application environment and provider-controlled target-bound credential; use a private temporary CLI env file where the supported CLI needs one. Protect and remove temporary credentials on success, failure, and cancellation. Before executing a real push, verify the staged input fingerprint matches the fingerprint in the engine's request/saved plan; fail with replan guidance if it changed. Never quietly deploy a different snapshot from a reviewed plan.

#### Target and side-effect isolation

Require a deployment-specific key whose encoded deployment identifier matches `deploymentName`; this routing check is not a claim that the provider can authenticate a token offline. Confirm the selected cloud target with supported reads before execution and preserve regional URLs. Reject project-wide and project preview-provisioning keys, local/self-hosted targets, mismatches, and missing credentials. Do not read an old key from state when the desired preview key is unknown.

Rebuild the child environment from documented runtime essentials and explicit app inputs. Remove conflicting Convex targeting/override variables and ambient CI token-minting inputs; never forward the management provider token as a fallback. Pass secrets through the controlled environment or protected temporary file, never `--admin-key` arguments. Retain noninteractive stdin and a bounded timeout. Do not use `--preview-create`, `--preview-name`, `--cmd`, `--preview-run`, run functions, or arbitrary extra CLI flags.

Use the installed CLI's verified existing-deployment push path, with compatibility cases for production, development, and existing preview/custom cloud targets; do not guess unsupported command variants or silently switch to a default production target. Only verified target/version combinations are advertised. Code deployment never claims or recreates a preview deployment.

The initial resource does not own AuthKit provisioning, deployment env synchronization, or WorkOS configuration. Suppress those automatic paths for both real execution and preview validation, or fail before execution when suppression cannot be established. The inspected CLI exposes a hidden `--skip-workos-check` flag; its use is version-gated and covered by compatibility fixtures and controlled acceptance, not treated as a stable undocumented API. Do not suppress missing-environment/schema errors or blanket-approve large-index/unstaging checks. Preserve those safeguards unless a narrowly typed apply acknowledgment is explicit.

#### Lifecycle and release evidence

| Callback | Behavior |
| --- | --- |
| Create, real apply | Push the staged snapshot and record successful fingerprint, target, CLI version, and completion evidence |
| Update, real apply | Push only when the effective fingerprint or explicit redeploy trigger changes; otherwise update local policy/auth state without pushing |
| Create/Update, preview, option false | Return planned outputs without launching deployment CLI |
| Create/Update, preview, option true, prerequisites known | Run verified `deploy --dry-run`, report validation outcome, and fail preview on known-input validation errors |
| Create/Update, preview, prerequisites unknown | Preserve unknowns and emit a skipped-validation diagnostic; do not provision dependencies or use stale auth |
| Read | Check target existence through management reads; preserve historical release evidence without running deployment CLI |
| Delete | Forget the release receipt without clearing code, deleting infrastructure, revoking keys, or reversing data changes |
| Import | Reject initially: remote metadata cannot reconstruct source, workspace dependencies, or the original fingerprint |

Run preview validation only in genuine preview create/update callbacks. Never force a synthetic diff, invoke dry-run from Check/Diff/Read, or promise validation on every no-change preview. An option-only update may validate during preview but does not push during apply. Unknown prerequisites are visible skips; known missing files/runtime, mismatched targets, incompatible versions, or validation failures remain errors.

`lastAppliedFingerprint` and successful-apply metadata change only after a confirmed successful real push. Preview success, skipped validation, source hashing, and a later deployment timestamp must not manufacture those outputs. Expose preview validation status only as preview diagnostics/outputs, not as a durable successful release. A timestamp is at most an advisory remote-change signal; do not claim complete remote code drift detection.

The deploy CLI's dry-run can execute application tooling, generate isolated files, and issue remote evaluation requests. The preview contract forbids live code/schema activation, infrastructure creation/deletion, permission changes, deployment env writes, and integration changes; it does not ban every HTTP POST or claim zero server-side evaluation work. Test the distinction. Execute only trusted code: evaluating application configuration with credentials is not a security sandbox.

Collect bounded subprocess output, redact before logging, and avoid persisting unredacted CLI logs or source contents in resource state. Propagate cancellation and attempt process-tree termination on Windows and Unix, including Node children. A local timeout/exit failure may occur after remote work, so report uncertainty and preserve the previous successful fingerprint. Do not add provider-level blind subprocess retries; document that the upstream CLI has its own version-specific request behavior.

Reapplying an earlier source revision is another deployment, not rollback of data, indexes, schema transitions, or integration changes. One code owner per target is the supported model; serialize same-target runs within a provider process and document that other stacks/CI jobs need external coordination.

### 9. Verification and quality tools

Use these complementary layers:

| Layer | Mechanism | Required evidence |
| --- | --- | --- |
| Unit | Go table/property/fuzz tests where useful | ID codecs, modes, validation, diff/replacement, read normalization, redaction |
| HTTP contract | `httptest` server and sentinel fixtures | Headers, paths, repeated queries, bodies, 200/201/204, empty/error responses, retry/cancel |
| CLI process | Fake executable/runner plus pinned real CLI compatibility cases | Version/entrypoint, args/env, dry-run flags, source snapshot, redaction, exit/timeout/process-tree cleanup |
| Protocol | Framework in-process integration tests | Configuration, unknowns, secrets, detailed diff, CRUD/invoke, partial state |
| Real engine | Pulumi CLI/Automation API, fake API, controlled CLI runner | Lifecycle, no-op convergence, import limitations, operation receipts, source changes, optional preview validation without live mutation |
| SDK | TypeScript compilation, Vitest | Public types, options, secret propagation, provider selection |
| Acceptance | Explicit tagged suites against Convex | Real contracts, deployed function behavior, dry-run non-activation, async behavior, cleanup and support evidence |
| Packaging | Isolated npm tarball consumers | pnpm resolution, metadata, clean plugin installation, supported platform execution |

Fixture servers reject unregistered calls; offline suites reject external hosts. Disable incidental Pulumi update/plugin network checks during offline engine runs and explicitly install the test plugin locally. Keep clean online plugin acquisition as a separate packaging/release test.

Add fingerprint fixtures for imported workspace sources, lockfiles, CLI/settings changes, excluded codegen, secret-derived metadata, and saved-plan/source mismatches. Process tests verify no CLI execution by default, unknown-input skips, rejected target/key combinations, preview-only option/auth changes without real pushes, no source-checkout writes, and no automatic CLI installation. Compatibility tests specifically exercise AuthKit preflight suppression; mocks alone cannot establish that raw dry-run is safe. Opt-in acceptance deploys a tiny function, changes its source, and verifies behavior; dry-run must leave the prior deployed behavior and integration settings unchanged.

Use Go race tests for concurrency-sensitive packages. Set initial coverage gates to 90% statement coverage for handwritten Go packages and 90% lines/branches for handwritten TypeScript where executable code exists, excluding generated code and fixtures. Full documented lifecycle/edge-case scenarios remain mandatory even when aggregate percentages pass; coverage rules must not pass vacuously when code is omitted.

Go quality uses `gofmt`, `go vet`, and pinned golangci-lint. Handwritten TypeScript uses pinned Oxlint with TypeScript-aware rules, `tsc --noEmit` for type checking, and Prettier. Do not claim Oxlint replaces type checking or Prettier. If a selected Oxlint version needs an optional type-aware component, pin it explicitly or use supported rules without pretending type-aware coverage exists. Exclude generated code from handwritten lint/style policies, but compile it and verify generation deterministically.

Root scripts provide portable `generate`, `generate:check`, `lint`, `format:check`, `typecheck`, `test`, `test:engine`, `test:acceptance`, and `pack:check` entry points. Separate mutable generation/format commands from CI's read-only checks.

Acceptance requires a dedicated team/service account, unique per-run names, explicit opt-in, bounded polling, and cleanup records written as soon as an identity is known. Privileged token/member/role/recovery tests use a separate opt-in; restricted integration tests need actual approval. Never run live suites on untrusted fork code with secrets or treat skips as passes.

### 10. Distribution and examples

Generate the schema and SDK from pinned tools, preserving handwritten overlays/tests. SDK package version, plugin version, schema version metadata, release tag, and download metadata must match. Do not assume the scaffold's `1.0.0` proves an existing public release; confirm publication history before choosing the first release tag.

Build `pulumi-resource-convex` binaries for Windows amd64 and Linux/Darwin amd64/arm64. Publish platform archives, checksums, and release metadata; configure SDK plugin acquisition using the actual release host. Use real Windows executables, not Unix shell wrappers. Public SDK dependencies include the Pulumi consumer SDK, not the Go toolchain or `@convex-dev/platform`.

Validate packed npm contents and install in a temporary consumer outside the workspace with pnpm. Test uncached plugin acquisition against release-candidate artifacts as well as local-plugin engine runs. Generate only the Node.js SDK in release automation.

Examples compile against the public package and demonstrate baseline infrastructure, explicit providers, default variables, domains with separately owned DNS, supported metadata-only import, rotation, triggered operations, and workspace code deployment with both preview policies. Document Node/CLI runtime compatibility, remote-runner filesystem/dependency requirements, source includes for monorepos, initial unknown-key skips, retained code on delete, unsupported code import, and rollback limits. The SDK has no implicit Convex CLI dependency; code examples install their own locked application package. Live examples clearly disclose cost and access requirements.

## Risks / Trade-offs

- **Upstream schema imperfections** -> Keep original/normalized contracts separate, allowlist corrections, and test all declared success statuses.
- **Restricted team-creation authentication is not described by the security array** -> Gate its executable implementation on verified official integration behavior and label missing evidence honestly.
- **OAuth key reuse undermines independent ownership** -> Restrict managed key resources to explicitly supported credential contexts and never guess revocation safety.
- **Name-based token deletion and member-scoped visibility** -> Resolve exact scoped metadata identity, require unambiguous selectors, protect active credentials, and fail safely on uncertainty.
- **Partial remote success before checkpointing** -> Persist known identities/partial outcomes where possible; avoid blind create retries and document reconciliation.
- **Nullable inputs lose meaning across serialization** -> Use explicit setting modes and engine-level reset/no-op tests.
- **Default/reference/domain uniqueness can force downtime** -> Resource-specific replacement ordering, clear previews, and Pulumi protection guidance.
- **Project deletion has a wider remote cascade than the stack graph** -> Prominent documentation and dedicated cascade tests.
- **API completeness can be confused with access or live verification** -> Separate mapped, contract-tested, live-verified, and restricted statuses in the manifest.
- **Broad surface increases maintenance cost** -> Deliver vertical slices while keeping full operation coverage and release evidence as completion gates.
- **CLI dry-run is not universally side-effect-free** -> Opt in explicitly, stage files, restrict keys/targets, suppress automatic integrations using tested versions, and fail safely when compatibility is unknown.
- **Workspace dependencies and generated files invalidate naive hashing** -> Track declared workspace sources/manifests/locks, stage the dependency graph, exclude generated output, and verify source consistency before apply.
- **CLI execution evaluates trusted application code with credentials** -> Do not describe it as a sandbox; isolate environment/working files, redact logs, and keep untrusted PRs away from live secrets.
- **Remote code is changed outside this stack** -> Expose historical release evidence honestly and document single-owner/external coordination rather than pretending timestamps prove source equality.

## Migration Plan

This is a greenfield implementation, not an existing state migration.

1. Establish the workspace, provider/client/schema pipeline, fake API, and one end-to-end project/deployment slice before expanding resource families.
2. Add the remaining mapped resources, queries, and operation receipts with per-family engine/contract tests, then add workspace code deployment and tested optional preview dry-run with process/source/engine coverage.
3. Run dedicated acceptance subsets, resolve verified contract differences, and publish accurate restricted/unverified statuses.
4. Validate version consistency, packed SDK installation, and cross-platform native plugin acquisition before the first release.
5. Pin candidate provider and application CLI versions in example/test stacks before rollout. Never downgrade a provider over incompatible state without an exported state backup and a tested migration. Deleting operation/code receipts does not roll back remote effects; reapplying older source does not undo application data or schema/index effects automatically.

## Open Questions

- Which repository/release host should supply provider archives and npm provenance metadata? No Git remote is configured; this is release configuration, not an architecture decision.
- Which dedicated team/service-account credentials and approved integration access will be available for acceptance? Lack of privileged credentials changes verification status, not the public operation mapping or permission model.

## References

- Convex Management contract: https://api.convex.dev/v1/openapi.json
- Convex platform workflow and credential ownership: https://docs.convex.dev/platform-apis
- Pulumi Go Provider SDK: https://www.pulumi.com/docs/iac/guides/building-extending/packages/pulumi-go-provider-sdk/
- Native provider boilerplate: https://github.com/pulumi/pulumi-provider-boilerplate
- Native framework reference: https://github.com/pulumi/pulumi-command
- AWS bridge and SDK conventions: https://github.com/pulumi/pulumi-aws
- Dynamic-provider limitations: https://www.pulumi.com/docs/iac/concepts/providers/dynamic-providers/
- Convex CLI deploy options: https://docs.convex.dev/cli/reference/deploy
- Convex deployment-specific versus preview key semantics: https://docs.convex.dev/cli/deploy-key-types
- Inspected published CLI deployment path: https://unpkg.com/convex@1.52.0/src/cli/lib/deploy2.ts
- Inspected published CLI target/auth selection: https://unpkg.com/convex@1.52.0/src/cli/lib/deploymentSelection.ts
- Docker-build preview-option reference: https://www.pulumi.com/registry/packages/docker-build/api-docs/image/
