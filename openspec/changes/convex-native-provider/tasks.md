# Tasks

Implement in dependency order. These tasks prepare and verify release artifacts; they do not authorize publishing packages, creating release tags, or running live tests without the explicit credentials/opt-ins described in the design. Keep test and documentation updates in each feature group.

## 1. Workspace and native provider skeleton

- [x] 1.1 Establish `examples/`, `provider/`, and `sdk/nodejs/`; move public package ownership to `sdk/nodejs/`, make the root package private, and retain pinned pnpm workspace orchestration; verify manifest names, workspace resolution, and a frozen-lockfile install.
- [x] 1.2 Create the Go module and `pulumi-resource-convex` entry point using pinned Pulumi framework dependencies; verify the binary builds and returns plugin version information.
- [x] 1.3 Add portable workspace command entry points for generation, linting, formatting checks, type checking, tests, and package checks; verify command invocation on Windows and a Unix runner.
- [x] 1.4 Configure `gofmt`, `go vet`, golangci-lint, Oxlint, Prettier, strict TypeScript, and documented generated-code exclusions; verify intentional lint/type/format fixture violations fail the appropriate check without ESLint.
- [x] 1.5 Document the source layout, development prerequisites, pinned tools, and offline versus live commands; verify a clean checkout can follow the documented setup without Convex credentials.

## 2. Pinned API contract and direct HTTP client

- [x] 2.1 Vendor the exact upstream Management OpenAPI document and provenance/checksum metadata; create the operation inventory with the design's mappings and restrictions; verify method/path set equality against the snapshot.
- [x] 2.2 Implement allowlisted normalization for missing path-parameter schemas and conflicting-evidence rejection, with fixtures and correction documentation; verify the original snapshot remains unchanged and normalization is deterministic.
- [x] 2.3 Pin and configure Go client generation, including response-name collision handling and Go integer types; verify regeneration is stable and the generated client compiles.
- [x] 2.4 Implement per-provider authenticated transport, endpoint validation, explicit insecure-development support, and redirect protection; verify precedence, multi-provider isolation, and cross-origin credential protection with HTTP-contract tests.
- [x] 2.5 Implement success/error decoding for declared 200/201/204 responses, bodyless responses, bounded error bodies, and redacted diagnostics; verify team/token/role 201 fixtures, transfer 204 fixtures, and sentinel-secret regression tests.
- [x] 2.6 Implement context-aware safe retries, bounded backoff, deadlines, cancellation, and operation-specific retry policies; verify no replay after ambiguous creates/minting and correct throttled-read/cancellation behavior.
- [x] 2.7 Implement page traversal helpers, repeated-cursor protection, query omission rules, and exact repeated-filter serialization; verify multi-page, nullable-filter, empty-page, and repeated-cursor fixtures.
- [x] 2.8 Add contract refresh and read-only generation-check commands plus adapter/contract documentation; verify an intentional unmapped operation or stale generated file fails the corresponding check.

## 3. Provider configuration, schema, and test harness

- [x] 3.1 Implement explicit/default provider configuration with secret token, endpoint, team convenience default, timeouts/retry settings, and credential-context declaration; verify CheckConfig/DiffConfig, unknown-preview configuration, and absence of mandatory token-detail calls.
- [x] 3.2 Add schema registration, stable resource/module tokens, Node.js package metadata, and explicit secret/output dependency annotations; verify generated schema loading and token/secret assertions in protocol tests.
- [x] 3.3 Implement and document validated integer and versioned composite-ID codecs without secret-bearing IDs; verify round trips, escaping, malformed IDs, integer bounds, and fuzz cases.
- [x] 3.4 Build a strict local fake Management API with request recording and blocked unexpected network access; verify unregistered paths and external hosts fail tests rather than contacting Convex.
- [x] 3.5 Add framework protocol helpers and real Pulumi engine execution against a locally installed test plugin; verify a minimal fixture stack previews, updates, refreshes, and destroys without online plugin lookup.
- [x] 3.6 Add dedicated-team acceptance harnesses, explicit ordinary/privileged opt-ins, unique naming, bounded polling, immediate cleanup records, and test documentation; verify dry-run/disabled paths create nothing and failure cleanup only targets run-owned identities.

## 4. Project vertical slice

- [x] 4.1 Implement project create without implicit deployments, authoritative read, name/slug/tag updates, and idempotent delete; verify API-contract and unit tests cover empty tags, slug patching, access errors, and missing objects.
- [x] 4.2 Implement decimal-ID import/input reconstruction and partial-state reporting for create-then-patch/read failures; verify protocol tests retain known identity and do not trigger a second create.
- [x] 4.3 Add project engine lifecycle, unchanged-reapply, drift, import, and cascade tests; verify zero-write previews and no-op updates against the fake API.
- [x] 4.4 Add project acceptance cases and public lifecycle/import/protection documentation; verify acceptance is opt-in and examples explain project-wide deletion cascades.

## 5. Cloud deployment lifecycle and transfer

- [x] 5.1 Implement cloud deployment creation/read/delete, discriminated local-record rejection, and authoritative URL outputs; verify all supported deployment types and region-specific URL fixtures.
- [x] 5.2 Implement supported in-place deployment settings and explicit boolean/expiration modes with unmanaged omission semantics; verify unit/contract cases for override, reset, clear, unknown values, and conflicting inputs.
- [x] 5.3 Implement region replacement, default/reference constraint validation, and safe resource-specific replacement ordering; verify detailed previews identify replacement causes and uniqueness conflicts.
- [x] 5.4 Implement explicitly consented same-team `projectId` transfer, 204 success handling, follow-up reads, and partial state after later failure; verify no-consent and cross-team cases perform no transfer or deletion.
- [x] 5.5 Implement deployment import and drift-aware input reconstruction without adopting unrelated optional settings; verify imported and refreshed resources converge without perpetual setting-mode diffs.
- [x] 5.6 Add engine tests for dependent unknowns, create/no-op/update/reset/refresh/import/replacement/transfer/destroy; verify all previews are mutation-free and IDs remain stable for updates/transfers.
- [x] 5.7 Add deployment acceptance cases and a project/deployment example with URL, default-status, transfer-consent, recovery-window, and downtime documentation; verify examples compile and preview against fixtures.

## 6. Domains and default environment variables

- [x] 6.1 Implement custom-domain create/read/import/delete and identity-driven replacement with uniqueness safeguards; verify contract/unit tests preserve unrelated domains and report ambiguous attachments.
- [x] 6.2 Expose asynchronous verification outputs without DNS management or hidden revalidation writes; verify pending-to-verified refresh and bounded domain lifecycle engine cases.
- [x] 6.3 Implement one-tuple default-variable upsert/read/import/delete with filtered/coalesced response handling; verify type isolation, complete exact-filtered lookup, fail-closed unexpected pagination without fabricated continuation controls, secret values, and missing-versus-forbidden cases.
- [x] 6.4 Implement explicit opt-in propagation for create/update/delete and document asynchronous submission semantics; verify request flags default false and never claim all deployments have converged.
- [x] 6.5 Add domain/default-variable lifecycle and secret-output engine tests plus opt-in acceptance cases; verify no-op convergence, identity replacement, idempotent deletion, and no plaintext values in diagnostics.
- [x] 6.6 Add configuration/import examples and documentation separating default variables from running deployment variables and domain attachment from DNS; verify examples compile and run fixture previews.

## 7. Credential resources and rotation

- [x] 7.1 Implement shared credential metadata correlation, scoped identity, unique default names, verified deletion selectors, active-provider-token protection, and prior-secret retention; verify duplicate-name, visibility, metadata-only import, and self-revocation tests.
- [x] 7.2 Implement deploy-key and preview-key resources with supported non-OAuth credential-context requirements, action/expiry validation, and secret outputs; verify OAuth/unknown-context rejection occurs before creation or revocation.
- [x] 7.3 Implement personal access-token resources with PAT requirements and verified name/secret deletion behavior; verify unit/protocol fixtures preserve secrets and distinguish scoped visibility from global absence.
- [x] 7.4 Implement team access-token resources using typed 201 creation responses and supported metadata reads; verify token extraction/correlation, denied-token contexts, and unexpected-response uncertainty without blind replay.
- [x] 7.5 Implement explicit rotation triggers and safe create-before-delete or conflict handling for immutable credential changes; verify no additional token creation on an unchanged trigger.
- [x] 7.6 Add per-credential engine lifecycle, metadata-only import, expiration, rotation-ordering, secret-classification, and ambiguous-failure tests; verify no plaintext key/token material in captured diagnostics.
- [x] 7.7 Add separately authorized credential acceptance cases and credential ownership/import/rotation documentation; verify the documented examples use an independently managed bootstrap credential and explain OAuth restrictions.

## 8. Custom roles

- [x] 8.1 Implement custom-role create from typed 201 responses, paginated read/import, update, and delete using stable identity; verify statement meaning, identity retention, later-page lookup, and response contract tests.
- [x] 8.2 Preserve role-in-use errors without implicit membership changes and report partial outcomes safely; verify rejection tests observe no reassignment or privilege escalation.
- [x] 8.3 Add role engine lifecycle/no-op/import tests, explicitly authorized acceptance cases, and role/assignment documentation; verify scopes and example statements compile without silently expanding privileges.

## 9. Complete read-only function surface

- [x] 9.1 Register project/deployment lookup variants and project/tag/deployment/class/region/local/deleted listings with typed selectors and pagination; verify each mapped GET has contract tests and selector-conflict cases.
- [x] 9.2 Register key/token/details/domain/default-variable/custom-role queries with secret classification where needed; verify ordinary and output-form functions use explicit provider routing and return declared variants.
- [x] 9.3 Register team-member, pending-invitation, and audit-event queries with documented PAT/team-token restrictions and filtering; verify query serialization and authorization failures without fabricated empty results.
- [x] 9.4 Connect all GET mappings to inventory evidence and generated API documentation; verify operation-accounting checks find no unmapped read and example output-form queries type-check.

## 10. Explicit management operation receipts

- [x] 10.1 Implement shared operation execution-key validation, replace-on-intent changes, mutation-free preview, historical receipt reads, rejected import, no-op delete, and uncertain-outcome partial state; verify protocol and engine receipt lifecycle cases.
- [x] 10.2 Implement project/deployment recovery operations with supported outcome reads and documented recovery limitations; verify window failures and no implicit restoration of domains, expiration, or default status.
- [x] 10.3 Implement invitation creation/cancellation and member-role-change operations with role/custom-role exclusivity; verify PAT requirements, accepted-invitation non-replay, and no permission rollback on receipt deletion.
- [x] 10.4 Implement custom-domain revalidation and local AI gateway token operations with secret token outputs; verify pending validation behavior, no minting during preview/refresh, and explicit replay after expiry.
- [x] 10.5 Implement the restricted team-creation surface with acknowledgment and typed 201 response handling; verify the approved authentication workflow through official evidence before enabling execution, otherwise retain a safe restricted/unverified guard and explicit support status; verify rejection and no undocumented fallback with fixtures.
- [x] 10.6 Add operation-family engine tests, separately authorized acceptance cases, and examples explaining execution keys, irreversible effects, receipt loss, uncertainty, and short-lived tokens; verify no action is replayed by no-op apply or refresh.

## 11. Workspace code deployment and optional preview validation

- [x] 11.1 Implement application-local Convex CLI/entrypoint resolution and Node/version compatibility preflight with fake-runner tests and runtime prerequisite documentation; verify no global/latest CLI, shell interpolation, implicit installation, or management-only runtime dependency.
- [x] 11.2 Implement deterministic declared-workspace source/effective-release fingerprints with source-path documentation; verify monorepo imports, config/manifests/locks/CLI changes, platform-neutral ordering, generated/cache exclusions, and no public secret-derived hashes.
- [x] 11.3 Implement isolated execution-workspace staging with preserved pnpm dependency resolution and protected temporary credential cleanup; verify linked packages, paths with spaces, codegen/cache writes, declared symlink boundaries, and unchanged caller checkout on success/failure.
- [x] 11.4 Implement explicit target-bound key validation, supported cloud-target reads, and child-environment isolation; verify mismatched/project/preview-provisioning keys, local/self-hosted targets, stale-state credentials, ambient overrides, and saved-login fallback are rejected without a push or provisioning request.
- [x] 11.5 Implement version-gated suppression of automatic AuthKit/integration side effects for both real execution and dry-run, using the inspected CLI behavior only after testing it; verify protected preflight fixtures and safe rejection of unverified versions/settings, without arbitrary hooks or blanket destructive confirmations.
- [x] 11.6 Implement `CodeDeployment` registration and real create/update/read/delete/import semantics with last-successful fingerprint state; verify source/trigger-driven pushes, no-op applies, credential-only updates without pushes, target replacement with non-destructive receipt deletion, read without CLI, and actionable import rejection.
- [x] 11.7 Implement `dryRunOnPreview` with false default in genuine preview create/update callbacks; verify disabled execution, known-input success/failure, unknown prerequisites with visible skips, no stale-value substitution, no synthetic diffs, and option-only changes without real apply pushes.
- [x] 11.8 Implement bounded redacted subprocess diagnostics, noninteractive execution, Windows/Unix process-tree cancellation, and uncertain-outcome handling without provider-level blind retries; verify stdout/stderr sentinel redaction, timeouts, partial remote outcomes, prior successful-state retention, and credential cleanup.
- [x] 11.9 Add real-engine code lifecycle tests using the fake API and controlled runner; verify source-triggered updates, explicit redeploy, plan/apply snapshot mismatch rejection, generated-output non-loops, both preview modes, no remote activation/provisioning in preview, and retained code after receipt deletion.
- [x] 11.10 Add pinned real-CLI compatibility cases for supported production, development, existing preview/custom targets, and dry-run integration suppression; verify exact supported versions/target combinations are reported and optional validation is not equated with every no-change preview or a full deployment rehearsal.
- [x] 11.11 Add generated code-deployment API documentation and a checked-out workspace example showing source includes, explicit key dependencies, runtime setup, optional validation, unknown-key skips, and rollback/import/drift limits; verify example compilation and fixture previews without live credentials.
- [x] 11.12 Add explicitly enabled code acceptance cases deploying and changing a tiny function, plus optional dry-run validation; verify function behavior, no activation/integration changes during dry-run, no checkout modification, cleanup of only run-owned infrastructure, and clear not-run reporting without authorized credentials.
- [x] 11.13 Derive default source tracking from the application's `convex.json` functions directory and pinned CLI fallbacks; verify custom/literal paths, explicit include overrides, config/source fingerprint changes, exclusions, invalid/escaping config rejection, isolated staging/replan safety and protocol/engine convergence; regenerate source documentation and SDK metadata.

## 12. Generated TypeScript consumer SDK

- [x] 12.1 Finalize inferred schema metadata and deterministic Node.js generation into `sdk/nodejs/` without deleting tests/overlays; verify clean regeneration, stable tokens including `CodeDeployment`, agreed npm name, and version alignment.
- [x] 12.2 Add compile-time and Vitest consumer tests for resource inputs/outputs, static lookups, functions/output forms, explicit providers, standard options, code-deployment/preview inputs, and secret behavior; verify strict TypeScript and the applicable handwritten-code coverage gate.
- [x] 12.3 Complete the example suite for baseline infrastructure, explicit providers, configuration, supported import, rotation, management operations, and workspace code deployment; verify every example compiles against the public SDK and previews through fake API/CLI runners without credentials.
- [x] 12.4 Document default/explicit configuration, import-ID grammar, reset modes, code runtime/source tracking, preview skips and compatibility, unsupported code import, privileged requirements, and resource/operation/release distinctions; verify documented symbols and commands against the generated SDK.
- [x] 12.5 Pack the public SDK and install it with pnpm in an isolated external consumer; verify runtime imports, declaration resolution, required files, plugin metadata, no workspace-only/platform-package dependency, and no implicitly installed application CLI.

## 13. CI and release-artifact preparation

- [x] 13.1 Add read-only CI gates for frozen installs, Go/TypeScript quality, unit/contract/process/protocol/engine tests, race checks, coverage thresholds, operation accounting, CLI compatibility, and deterministic generation; verify a clean run succeeds and intentional stale artifacts or missing coverage fail.
- [x] 13.2 Add supported-platform jobs and build native Windows amd64 plus Linux/Darwin amd64/arm64 artifacts with checksums; verify binary versions and representative management/code CLI fixture execution, including paths with spaces and process cancellation.
- [x] 13.3 Parameterize the authorized release host/repository and provenance inputs, confirm package publication history before selecting version metadata, and prepare SDK/plugin artifact workflows without publishing; verify missing release inputs fail clearly and all candidate versions agree.
- [ ] 13.4 Test clean, uncached plugin acquisition from candidate archive fixtures and a configured candidate host when supplied; verify SDK metadata selects the correct platform/version without relying on a cached local plugin or Go installation.
- [x] 13.5 Add manually authorized ordinary/privileged/restricted and code acceptance jobs and release-evidence reporting; verify skips are distinct from passes, CLI compatibility is reported, and fork pull requests cannot execute live code with secrets.
- [x] 13.6 Generate the public support matrix and contributor/release documentation from operation and CLI evidence; verify every pinned management operation has a public mapping/status and code deployment has distinct runtime/target/version/preview restrictions.

## 14. Integrated readiness verification

- [x] 14.1 Run the complete offline quality/generation/test/package suite from a clean checkout; verify reproducibility, infrastructure/code convergence, default preview safety, guarded opt-in dry-run, and no secret leakage across the combined stack.
- [x] 14.2 Run only explicitly authorized live subsets when credentials are supplied, otherwise record them as not run; verify cleanup results and restricted/unverified API/CLI statuses are included in the readiness report without claiming a comprehensive live pass.
- [x] 14.3 Review the eight capability specifications against delivered schema, infrastructure/code lifecycles, operation inventory, CLI compatibility evidence, examples, and candidate artifacts; verify each requirement/scenario has evidence or an explicitly reported unresolved restriction before declaring implementation ready.
