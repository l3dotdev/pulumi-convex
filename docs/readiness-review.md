# Native provider requirement review

**Later distribution update:** task 13.4 has passed against the actual GitHub
release host; all 83 implementation tasks are complete. GitHub v1.0.0 and npm
version 1.0.0 are published, and the registry-consumer/hosted-acquisition check
passed. See [distribution verification](release-verification.md).
The original assessment and outstanding issues below are retained as historical
review evidence, not the current publication status.

Reviewed on 2026-12-30 against implementation commit
`f818e7e6e093ac0a0d926a5f0ec644f95b99d918`, the approved
`openspec/changes/archive/2026-12-30-convex-native-provider/`
proposal/design/eight delta specs, and
[native CI run 52640802203](native-verification.md).

## Assessment

| Dimension    | Result                                                                                                                                                                                                                                                                               |
| ------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Completeness | The clean-checkout CI, platform and integrated offline gates passed. Hosted acquisition task 13.4 remains incomplete. This document supplies the separate review requested by task 14.3.                                                                                             |
| Correctness  | All 80 added requirements and their 152 scenarios have implementation/test/documentation or explicit restriction mappings below. Actual GitHub-hosted acquisition and live Convex behavior are **not verified**; fixture coverage is not a substitute for either.                    |
| Coherence    | Native Go/direct API, generated Node.js-only SDK, explicit operation/code receipts, installed application CLI, safe preview defaults and independent credential ownership follow the approved design. No contradictory lifecycle or layout decision was found in the reviewed paths. |

This is a source/evidence review, not an independent security audit or a new
execution of the entire suite. The recorded five-platform run executes the
referenced ordinary tests, full engine suites and raw CLI fixtures. Acceptance
code exists but all nine acceptance cases per job skipped: **0 live passes**.
No archive, release, tag, push, publication, or live mutation is authorized here.

Later, separately authorized [live runs](live-verification.md) passed project and
default-variable and separately authorized base-code cases, and failed the
audit-dependent code/dry-run case with completed cleanup. Those later results do not retroactively change the offline
CI evidence or constitute live Pulumi engine verification.

### Post-CI functions-directory correction

The later `CodeDeployment` source-selection fix adds four scenarios to the
code-deployment spec (156 scenarios total). It follows the application's
`convex.json` `"functions"` directory and pinned CLI fallbacks rather than
hardcoding `convex/**`. Evidence is in
`I/code/snapshot_test.go:TestSnapshotDefaultFunctionsDirectory`,
`TestSnapshotCustomFunctionsChangesExclusionsAndExplicitOverrides`,
`TestSnapshotRejectsInvalidFunctionsConfigWithoutEchoingContents`,
`I/code/stage_test.go:TestStageCustomFunctionsDirectoryAndConfigReplan`,
`I/code/resource_protocol_test.go:TestCodeProtocolCustomFunctionsDirectoryChangesTriggerUpdate`,
and `E/code_deployment_test.go:TestCodeEngineCustomFunctionsDirectory`.
The raw pinned-CLI fixture also covers custom paths for apply and dry-run.
These checks passed locally on Windows; they do not extend the earlier
five-platform CI or live evidence to this later fix.

### Outstanding issues

1. **CRITICAL — task 13.4 is incomplete.** Fixture acquisition passes natively on
   all five platforms, but matching assets have not been verified on the actual
   configured GitHub Releases host. Complete separately authorized asset
   preparation and a clean real-host acquisition check before marking that task
   complete or declaring distribution ready. Do not satisfy it with a cached
   plugin, Go build, loopback override, or merely a configured URL.
2. **WARNING — live behavior is not verified.** Ordinary/privileged/code
   acceptance requires dedicated credentials and explicit scope authorization.
   Keep live support statuses NOT RUN until those tests actually execute; do not
   infer production contracts or integration safety from this review.
3. **Restricted behavior — team creation stays disabled.** Its acknowledgment,
   schema and typed 201 fixture do not establish approved integration
   authentication. The unconditional preflight guard is intentional and has no
   environment, PAT, OAuth, or alternate-endpoint bypass.

Windows race checks were not run; Linux/macOS race checks passed. This is an
explicit evidence limit, not a Windows concurrency pass. Candidate metadata is
not signed provenance. First-release version, npm authority and actual
publishing/provenance execution remain separately authorized distribution work.

## Reading the trace tables

Each row names an exact delta-spec requirement and **all** its scenario titles.
Evidence references are repository-relative source paths at the reviewed commit.
Within the tables, `I/` expands to `provider/internal/`, `E/` to
`provider/tests/engine/`, and `S/` to `scripts/`. A test-file reference covers its
named scenario assertions, not just the existence of a test function.

Shared registration/schema evidence:
`provider/internal/provider/provider.go:63-135`,
`provider/internal/provider/provider_test.go:30`, `provider/schema.json`, and
the generated `sdk/nodejs/` bindings. The public API contains nine reconciled
infrastructure families, eight operation classes, separate `CodeDeployment`,
and all 25 GET functions. The 54-operation inventory and
[support matrix](support.generated.md) distinguish implementation, fixture and
live status; they do not claim team creation is enabled.

## Management API — 9 requirements / 17 scenarios

Implementation anchors: `provider/internal/management/client.go:43-181`,
`provider/internal/management/retry.go:19-71`, the bounded response/catalog/paging
adapters, and `provider/internal/contract/`.

| Requirement                               | Scenarios reviewed                                                                     | Evidence / result                                                                                                                                                                                                                                                                                                            |
| ----------------------------------------- | -------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Complete management operation accounting  | Operation coverage is checked; Privileged endpoint is documented                       | `I/contract/inventory_test.go:26-74`, `I/contract/check_test.go:69`, `provider/api/operations.json`, `S/support-matrix.mjs:29-109`; exact operation-set checks reject omissions and preserve restricted status.                                                                                                              |
| Isolated provider authentication          | Multiple providers use different credentials; Explicit token overrides the environment | `I/management/client.go:43-87`, `I/management/client_test.go:18-115`, `I/configuration/config_test.go:28-108`; clients snapshot explicit credentials without global mutation or unknown-value fallback.                                                                                                                      |
| Safe endpoint handling                    | Untrusted redirect is returned; Local fixture server is configured                     | `I/management/client.go:90-181`, `I/management/client_test.go:48-81,116-211`; HTTPS default, explicit HTTP development opt-in and redirect/destination guards precede credential attachment.                                                                                                                                 |
| Actionable and secret-safe failures       | Authorization is denied during refresh; A response contains a token secret             | `I/management/response_test.go:161-208`, `I/resources/project_test.go:207`, `I/code/runner_test.go:79`; forbidden is not absence, raw transport/response secrets are not public diagnostics.                                                                                                                                 |
| Bounded and operation-aware retries       | A create response is lost; A safe read is throttled                                    | `I/management/retry.go:19-71`, `I/management/retry_test.go:17-175`; only safe reads retry, mutations retain uncertainty, cancellation/deadlines bound waits.                                                                                                                                                                 |
| Explicit pagination behavior              | A page has additional results; An optional selector is absent                          | `I/management/paging_test.go:18-169`, `I/functions/discovery_protocol_test.go:170`; cursor traversal, repeated-filter and nullable omission fixtures preserve the declared request contract.                                                                                                                                 |
| Verified continuation controls            | An operation has no verified cursor input                                              | `I/resources/default_environment_variable_test.go:209`, `I/functions/configuration_protocol_test.go:149`, `provider/api/evidence/default-variable-pagination.md`; unexpected incomplete default-variable results fail rather than invent cursor controls.                                                                    |
| Verified handling of incomplete contracts | A creation response lacks a declared body; The upstream specification changes          | `I/management/response_test.go:25-160`, `I/contract/normalize_test.go:23-78`, `I/contract/check_edges_test.go:21`; required typed bodies fail closed, original bytes/provenance are preserved and corrections allowlisted. A future upstream removal is a rejection/refresh case, not evidence that such a removal occurred. |
| Correct success status handling           | A team token or custom role is created; A deployment transfer succeeds                 | `I/management/response_test.go:25-116`, `I/resources/team_access_token_protocol_test.go:22`, `I/resources/custom_role_protocol_test.go:43`; typed 201 and bodyless 204 are tested, with no fabricated JSON body.                                                                                                             |

## Project deployments — 10 requirements / 21 scenarios

Implementation anchors: `provider/internal/resources/project.go:65-275`,
`provider/internal/resources/deployment.go`, `deployment_read.go`,
`deployment_settings.go`, `deployment_constraints.go`, and
`deployment_transfer.go:13-47`. Public deletion/cascade behavior is documented
in [project lifecycle](project.md) and [deployment lifecycle](deployment.md).

| Requirement                                   | Scenarios reviewed                                                                          | Evidence / result                                                                                                                                                                                                                     |
| --------------------------------------------- | ------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Independent project and deployment ownership  | A project is created alone; A deployment depends on a project                               | `I/resources/project.go:146-153`, `E/project_test.go:16`, `E/deployment_test.go:231`, `E/example_test.go:121`; project create omits deployment provisioning and resource outputs carry graph dependencies.                            |
| Stable resource identities                    | A mutable reference changes; An invalid ID is supplied                                      | `I/identity/identity_test.go:10`, `I/resources/deployment_test.go:200`, `E/deployment_test.go:231`; canonical nonnegative int64 strings and stable deployment names avoid JavaScript precision loss.                                  |
| Project reconciliation                        | Project metadata changes; Tags are cleared                                                  | `I/resources/project_test.go:152`, `E/project_reconciliation_test.go:100`; slug/name/tags update in place, explicit empty tags clear and converge.                                                                                    |
| Cloud deployment reconciliation               | A regional deployment is created; A local deployment is supplied for import                 | `I/resources/deployment_test.go:200-281`; API regional URLs are retained and local records are rejected as cloud resources.                                                                                                           |
| Explicit setting reset behavior               | A setting is reset; A setting is omitted                                                    | `I/resources/deployment_settings_test.go:19-156`, `I/resources/deployment_read_test.go:10-43`, `E/deployment_test.go:231`; explicit override/reset/never modes are distinct from unmanaged omission.                                  |
| Safe deployment updates and replacements      | Mutable deployment properties change; Region changes; A default deployment must be replaced | `I/resources/deployment_constraints_test.go:13-118`, `I/resources/deployment_settings_test.go:19`, `E/deployment_test.go:231`; detailed replacement/default/reference validation never silently takes over conflicts.                 |
| Explicit deployment transfer                  | Transfer consent is missing; A supported transfer is requested                              | `I/resources/deployment_transfer_test.go:13-93`, `I/resources/deployment_protocol_test.go:72`; explicit same-team consent, stable identity, 204 handling and retained partial association after later failure.                        |
| Authoritative refresh and import              | An existing deployment is imported; A managed project was deleted externally                | `I/resources/deployment_read_test.go:10-43`, `I/resources/project_test.go:207`, `E/deployment_test.go:363`, `E/project_reconciliation_test.go:162`; only authoritative missing removes state and unrelated settings remain unmanaged. |
| Mutation-free previews and convergent updates | The project ID is unknown during preview; The program is applied twice                      | `I/resources/project_protocol_test.go:36`, `I/resources/deployment_protocol_test.go:17`, `E/project_reconciliation_test.go:100`, `E/deployment_test.go:231`; unknown graph previews and no-op applies make no writes.                 |
| Idempotent and cascade-aware deletion         | A child is already absent; A project contains unmanaged deployments                         | `E/project_reconciliation_test.go:100`, `I/resources/deployment_test.go:282`, `I/resources/project.go:35-44`; already-missing deletion converges and project-wide cascades/protection are disclosed.                                  |

## Deployment configuration — 8 requirements / 14 scenarios

Implementation anchors:
`provider/internal/resources/custom_domain.go:45-183` and
`default_environment_variable.go:22-200`, with tuple-identity and exact-filtered
read helpers. See [configuration](configuration.md),
[domains](custom-domain.md), and [default variables](default-environment-variable.md).

| Requirement                                     | Scenarios reviewed                                                                 | Evidence / result                                                                                                                                                                                                                                                                                        |
| ----------------------------------------------- | ---------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Custom domain lifecycle                         | A domain is imported; The destination changes                                      | `I/resources/custom_domain_test.go:94,182`, `E/custom_domain_test.go:108`; composite identity includes deployment/destination/domain and identity changes replace.                                                                                                                                       |
| Observable asynchronous domain verification     | Domain creation succeeds before DNS verification; DNS verification completes later | `I/resources/custom_domain_test.go:254`, `E/custom_domain_test.go:212`; pending/verified timestamps come from reads, with no implicit DNS or revalidation write.                                                                                                                                         |
| Domain ownership and safe replacement           | An unrelated domain exists; A target domain attachment conflicts                   | `I/resources/custom_domain_test.go:94-214`, `E/custom_domain_test.go:108`; exact tuple deletion preserves other attachments and conflict/order checks reject takeover.                                                                                                                                   |
| Per-type default environment variable ownership | The same name applies to two types; One type is deleted                            | `I/resources/default_environment_variable_test.go:137`, `E/default_environment_variable_test.go:196`; writes/deletes own only the project/type/name tuple.                                                                                                                                               |
| Correct reads of coalesced default variables    | A list response combines deployment types; Default values are listed               | `I/resources/default_environment_variable_test.go:137`, `I/functions/configuration_protocol_test.go:98`, `E/configuration_discovery_test.go:16`; coalesced types are split and schema/protocol/Output query paths mark values secret. Plain Promise results require documented `pulumi.secret` wrapping. |
| Complete default-variable lookup                | A default-variable response unexpectedly requires pagination                       | `I/resources/default_environment_variable_test.go:209`, `I/functions/configuration_protocol_test.go:184`; exact filters plus `hasMore: false` are required; incomplete data never proves absence.                                                                                                        |
| Opt-in propagation to existing deployments      | Propagation is not requested; Propagation is explicitly requested                  | `I/resources/default_variable_propagation_test.go:11-116`; default false on create/update/delete; activation submits rollout, disabling alone does not; accepted submission is not convergence or replay authority.                                                                                      |
| Configuration lifecycle convergence             | Configuration is unchanged                                                         | `E/default_environment_variable_test.go:196,291`, `E/custom_domain_test.go:108,212`; refresh/import/no-op/idempotent delete and secret-state behavior are exercised.                                                                                                                                     |

## Access control — 9 requirements / 16 scenarios

Implementation anchors: `provider/internal/resources/credential_keys.go:30-100`,
the deploy/preview/personal/team credential controllers,
`provider/internal/credentials/secrets.go:10-149`, and `custom_role.go:37-180`.
See [credential ownership](credential-ownership.md).

| Requirement                                  | Scenarios reviewed                                                                | Evidence / result                                                                                                                                                                                                                                               |
| -------------------------------------------- | --------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Managed credential lifecycle                 | A deployment-scoped key is created; Credential permissions change                 | `I/resources/credential_keys_protocol_test.go:156,293`, `E/credential_keys_test.go:161`; supported scopes are independently owned, one-time secrets classified, immutable permissions/expiry replace.                                                           |
| One-time secret preservation                 | A created key is refreshed; An existing token is imported                         | `I/credentials/secrets_test.go:18`, `I/resources/team_access_token_protocol_test.go:22`, `E/access_tokens_test.go:201`; identity-bound old secrets survive refresh, metadata imports do not fabricate or mint them.                                             |
| Unambiguous credential identity and deletion | Duplicate token names exist; A listed token ID is not a supported delete selector | `I/credentials/secrets_test.go:49`, `I/resources/access_tokens_protocol_test.go:326`, `I/credentials/listing_test.go:93`; exact scoped ID correlation precedes secret/unique-name selection.                                                                    |
| Explicit credential rotation                 | Rotation is requested; A rotation trigger is unchanged                            | `E/credential_keys_test.go:161`, `E/access_tokens_test.go:201`, `E/credential_failures_test.go:13`; unchanged intent does not mint, replacements preserve ordering/old secrets and uncertain mint is not retried.                                               |
| OAuth ownership restrictions                 | OAuth credentials would be reused; Ownership cannot be established                | `I/resources/credential_keys.go:87-100`, `I/resources/credential_keys_protocol_test.go:231`; OAuth/unknown contexts reject before creation or revocation.                                                                                                       |
| Provider credential protection               | The active provider token is targeted; A token is invisible to the current member | `I/credentials/secrets.go:78-148`, `I/credentials/secrets_test.go:93`, `I/credentials/metadata_test.go:45`, `I/resources/team_access_token_protocol_test.go:152`; active identity/routing aliases protected and member visibility never implies global absence. |
| Verified token-creation contracts            | Token creation returns an unexpected response                                     | `I/resources/team_access_token_protocol_test.go:116`, `I/resources/access_tokens_protocol_test.go:353`; unexpected contracts produce uncertainty without fabricated secret or blind second create.                                                              |
| Custom role reconciliation                   | A role's statements change; The target role is on a later page                    | `I/resources/custom_role_protocol_test.go:43`, `I/resources/role_statements_test.go:10`, `E/custom_role_test.go:43`; 201 identity, later-page import, stable update and permission meaning are preserved.                                                       |
| In-use role deletion is not escalated        | A role is assigned to team members                                                | `I/resources/custom_role_protocol_test.go:245`, `E/custom_role_test.go:43`; in-use failure never detaches members, broadens privileges or silently retries reassignment.                                                                                        |

## Management operations — 9 requirements / 17 scenarios

Implementation anchors: `provider/internal/functions/` typed GET adapters;
`provider/internal/operations/controller.go:89-220`, `submit.go`, concrete
recovery/membership/deployment-action implementations, and
`team_creation.go:15-75`. See [operation receipts](operation-receipts.md),
[recovery](recovery.md), and [membership operations](membership-operations.md).

| Requirement                                 | Scenarios reviewed                                                                                       | Evidence / result                                                                                                                                                                                                                                                                                                                |
| ------------------------------------------- | -------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Complete read-only discovery surface        | A project is selected by slug; A filtered audit page is requested                                        | `I/functions/discovery_protocol_test.go:170`, `I/functions/team_protocol_test.go:70`, `E/discovery_test.go:13`; every GET is registered, with exact slug and audit filter serialization.                                                                                                                                         |
| Validated query selectors                   | Conflicting deployment selectors are supplied; Local deployments are listed                              | `I/functions/discovery_protocol_test.go:226`, `I/functions/common_test.go:56`, `E/configuration_discovery_test.go:16`; invalid selectors fail before network and local/cloud variants retain their kind.                                                                                                                         |
| Explicit operation resources                | An action is previewed; A read function is evaluated                                                     | `I/operations/controller_protocol_test.go:39`, `E/operation_receipt_test.go:47`, `E/discovery_test.go:13`; mutating actions are resources, preview is mutation-free, invokes perform reads only.                                                                                                                                 |
| Predictable operation receipt lifecycle     | A completed invitation operation is refreshed; An operation receipt is removed; An execution key changes | `I/operations/controller_protocol_test.go:70`, `E/membership_test.go:57`, `E/operation_receipt_test.go:47`; historical receipt read, no inverse delete and explicit replace-on-intent execution.                                                                                                                                 |
| Honest uncertain-outcome reporting          | A mutation response is lost                                                                              | `I/operations/controller_protocol_test.go:123`, `E/operation_receipt_test.go:104`; uncertain partial receipts remain historical, unchanged intent does not resubmit. Checkpoint loss is explicitly not exactly-once protection.                                                                                                  |
| Recovery preserves API limitations          | A deployment is recovered; Recovery is no longer available                                               | `I/operations/recovery_protocol_test.go:48-177`, `E/recovery_test.go:55,123`; reads observe outcomes without repairing settings/domains/defaults or creating replacement infrastructure outside the recovery window.                                                                                                             |
| Explicit invitation and member-role changes | A custom-role invitation is invalid; An incompatible token is used                                       | `I/operations/membership_protocol_test.go:128,164`, `E/membership_test.go:57`; role exclusivity and PAT-only guards prevent fallback identity or hidden permission reversal.                                                                                                                                                     |
| Short-lived token semantics                 | A minting receipt is refreshed after expiry                                                              | `I/operations/deployment_actions_protocol_test.go:47`, `E/deployment_actions_test.go:46`; secret token is a historical output, never auto-renewed by preview/refresh.                                                                                                                                                            |
| Restricted team creation is not team CRUD   | Restricted access is not acknowledged; An integration is not authorized                                  | `I/operations/team_creation.go:15-75`, `I/operations/team_creation_protocol_test.go:12`, `I/operations/team_creation_test.go:14`; acknowledgment validation and unconditional guard verified. Actual integration rejection/authentication is **NOT VERIFIED**, not simulated approval; only typed 201 contract fixture executes. |

## Code deployment — 14 requirements / 27 scenarios

Implementation anchors: `provider/internal/code/resource.go:14-279`,
`resolve.go`, `snapshot.go`, `stage.go:28-58`, `target.go`,
`command.go:16-51`, `runner.go`, and platform process-tree helpers.
See [code lifecycle](code-deployment.md) and
[installed workspace boundaries](code-workspaces.md).

| Requirement                                     | Scenarios reviewed                                                                    | Evidence / result                                                                                                                                                                                                                                                                                                    |
| ----------------------------------------------- | ------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Separate code and infrastructure ownership      | A backend is provisioned before code is pushed; Code deployment is removed            | `I/code/resource.go:118-140,194-209`, `E/code_deployment_test.go:94`, `E/code_example_test.go:13`; explicit graph/target reads and no-op receipt deletion retain backend/code.                                                                                                                                       |
| Installed workspace execution                   | The application CLI is unavailable; Only infrastructure is managed                    | `I/code/resolve_test.go:39-164`, `I/provider/provider.go:21-30`, `E/project_test.go:16`; local package/entrypoint/Node checks reject missing or unverified CLI, never install it; management native execution is independent.                                                                                        |
| Deterministic source change detection           | An imported workspace package changes; Only generated output changes                  | `I/code/snapshot_test.go:27-187`, `E/code_deployment_test.go:94`; tracked monorepo/config/locks/version/settings change release evidence; generated/cache files do not loop.                                                                                                                                         |
| Convergent code updates                         | A deployment is applied twice; Preview validation is enabled                          | `I/code/resource.go:92-105`, `I/code/resource_protocol_test.go:85`, `E/code_deployment_test.go:94`; auth/preview-policy-only updates do not push, explicit source/trigger changes do.                                                                                                                                |
| Explicit target-bound authentication            | A preview provisioning key is supplied; The supplied key names a different deployment | `I/code/target_test.go:15-98`, `I/code/target_test.go:99`; target-specific routing, read-only cloud verification and rebuilt environment reject provisioning/project/mismatched/ambient/login fallback keys.                                                                                                         |
| Optional preview dry-run                        | Preview validation is disabled; A known target is validated                           | `I/code/resource.go:143-167`, `I/code/resource_protocol_test.go:148`, `E/code_deployment_test.go:221`; false default launches no CLI; opted known-input dry-run surfaces failure without activation.                                                                                                                 |
| Unknown preview prerequisites are visible skips | A new key has no value yet                                                            | `I/code/resource_protocol_test.go:148`, `E/code_deployment_test.go:221`, `E/code_example_test.go:13`; visible skip, no old key/source substitution or dependency provisioning.                                                                                                                                       |
| Version-tested dry-run safety                   | AuthKit preflight would change configuration; CLI safety behavior is unverified       | `I/code/command_test.go:10`, `I/code/resource_protocol_test.go:236`, `provider/tests/cli-compatibility/compatibility.test.mjs`, `provider/api/code-compatibility.json`; pinned 1.52.0 guarded preflight and required suppression tested on every native platform. Actual live integration state is **NOT VERIFIED**. |
| Honest preview validation outcomes              | Dry-run succeeds; No code change is planned                                           | `I/code/resource.go:14-34,143-167,261-277`, `I/code/resource_protocol_test.go:148`, `docs/code-deployment.md`; preview does not advance successful release evidence or force a synthetic diff/every-preview validation promise.                                                                                      |
| Preserve the caller's workspace                 | CLI code generation writes files; Workspace links are used                            | `I/code/stage_test.go:12-211`, `provider/tests/cli-workspace/stage_test.go`, `E/code_deployment_test.go:94`; copied/remapped dependency graph, canonical aliases, protected temporary credentials and isolated generation preserve checkout bytes.                                                                   |
| Secret-safe bounded process execution           | The CLI emits a secret; Execution is canceled                                         | `I/code/runner_test.go:66-120`, `I/code/target_test.go:99`, `I/code/resource.go:241-256`; bounded double-redacted diagnostics, argument arrays, noninteractive stdin and tested Windows jobs/Unix groups terminate descendants.                                                                                      |
| Verified source and failure outcomes            | Source changes after planning; The process fails after a possible push                | `I/code/resource.go:180-193,264-277`, `E/code_deployment_test.go:163,181,245`; saved plans reject changed inputs before push, uncertain attempts retain prior success and do not replay.                                                                                                                             |
| Refresh and import limitations                  | Code changes outside Pulumi; Code-resource import is requested                        | `I/code/resource.go:118-136`, `I/code/resource_protocol_test.go:85,369`, `E/code_deployment_test.go:94`; refresh checks target only, no timestamp/source-equivalence claim or local CLI; unsupported import fails rather than manufacturing a release.                                                               |
| Explicit rollback and destructive-change limits | A destructive index change requires approval; An earlier source revision is applied   | `I/code/command_test.go:10`, `provider/tests/cli-compatibility/compatibility.test.mjs`, `I/code/resource_protocol_test.go:252`, `docs/code-deployment.md`; narrowly typed safeguards remain, reverting source requires another push and is not data/schema rollback.                                                 |

## TypeScript SDK — 10 requirements / 17 scenarios

Implementation anchors: `provider/internal/provider/provider.go:117-135`,
`provider/tools/sdk/`, generated `sdk/nodejs/` resources/functions/operation
namespace, and `scripts/package-check.mjs`.

| Requirement                                 | Scenarios reviewed                                                        | Evidence / result                                                                                                                                                                                                                                                                                                    |
| ------------------------------------------- | ------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Agreed source layout                        | A contributor opens the repository                                        | `docs/development.md`, root `package.json`, `pnpm-workspace.yaml`; provider/examples/public SDK ownership and setup commands match delivered layout.                                                                                                                                                                 |
| TypeScript-only public SDK                  | The consumer package is packed; A release is validated                    | `S/package-policy.test.mjs:32`, `S/release-policy.test.mjs`, `.github/workflows/candidate.yml`; public package/files/plugin metadata checked and candidate pipeline requires no Python/Go consumer SDK. Nothing published.                                                                                           |
| Idiomatic Pulumi TypeScript API             | A resource output is used as an input; A query depends on an output       | `sdk/nodejs/tests/consumer.test.ts:79-184,265-305`, `E/discovery_test.go:13`; typed inputs/outputs/string IDs/options/static metadata lookup and Output queries compile and route correctly.                                                                                                                         |
| Explicit and default provider configuration | Two teams use explicit providers; A configured token is previewed         | `I/configuration/config_test.go:28-108,174-237`, `I/functions/discovery_protocol_test.go:268`, `E/configuration_discovery_test.go:16`; per-provider routing, default config and encrypted secrets tested with real protocol/engine, not just SDK mocks.                                                              |
| Reproducible generated artifacts            | A generated SDK is stale                                                  | `provider/tools/sdk/main_test.go`, `I/contract/check_test.go:26`, `S/workspace.test.mjs`; pinned Node.js generation/version checks are deterministic and fail read-only on staleness.                                                                                                                                |
| Supported native plugin installation        | A Windows consumer previews infrastructure; A consumer lacks Go           | `S/plugin-fixture-check.mjs`, `S/package-check.mjs`, `docs/native-verification.md`; uncached automatic packed-SDK acquisition and preview pass without Go on all five targets. **Actual published-host acquisition remains unresolved (task 13.4)**; fixture success does not fulfill that final distribution claim. |
| Runnable and secret-safe examples           | An example is checked in CI; A user follows a domain example              | `E/example_test.go:18-131`, remaining `E/*example_test.go`, `examples/configuration/`, `docs/custom-domain.md`; public SDK examples compile/preview, disclose cost/secret requirements and separate DNS ownership.                                                                                                   |
| Typed code-deployment interface             | Code depends on new infrastructure; Preview dry-run is configured         | `sdk/nodejs/tests/consumer.test.ts:107-143`, `E/code_example_test.go:13`, generated `sdk/nodejs/codeDeployment.ts`; explicit typed graph, secret key, false default and last-success-versus-preview outputs.                                                                                                         |
| Explicit code runtime prerequisites         | A remote runner executes the provider; Only the native provider is needed | `S/package-policy.test.mjs:48-65`, `docs/code-workspaces.md`, `docs/development.md`; public SDK installs no Convex CLI and remote provider hosts require their own installed/locked application workspace and Node.                                                                                                  |
| Code-deployment workflow examples           | A first deployment is previewed                                           | `E/code_example_test.go:13`, `examples/code-deployment/`, `docs/code-deployment.md`; both policies preview with unknown-key skip and explain source/redeploy/retention/import/rollback limits.                                                                                                                       |

## Provider verification — 11 requirements / 23 scenarios

Implementation anchors: `.github/workflows/offline.yml`,
`.github/workflows/acceptance.yml`, `provider/internal/acceptance/`, the strict
fake API, `scripts/workspace.mjs` and quality/coverage/package policies.

| Requirement                                   | Scenarios reviewed                                                                                                                                          | Evidence / result                                                                                                                                                                                                                                                                              |
| --------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Comprehensive offline verification            | A test accidentally contacts production; A lifecycle branch lacks coverage                                                                                  | `I/testutil/api_test.go:47-95`, `S/go-coverage.test.mjs`, `docs/quality.md`, native run; unexpected hosts/routes fail and non-vacuous coverage/edge fixtures gate ordinary tests.                                                                                                              |
| Real provider protocol and engine tests       | A resource lifecycle is verified; An operation lifecycle is verified; A code release lifecycle is verified                                                  | `E/project_test.go:16`, `E/deployment_test.go:231`, `E/operation_receipt_test.go:47`, `E/code_deployment_test.go:94`; complete suites pass natively, distinct from consumer mocks.                                                                                                             |
| Preview and secret regression checks          | A preview creates a dependent graph; An error includes secret-bearing context; Optional CLI dry-run uses remote evaluation; Code preview inputs are unknown | `E/code_example_test.go:13`, `I/code/runner_test.go:79`, `provider/tests/cli-compatibility/raw-cli.test.mjs`, `E/code_deployment_test.go:221`; no provisioning/activation/permission/env/integration writes, secret sentinels absent, unknown prerequisites visibly skip.                      |
| CLI process and compatibility verification    | A CLI version cannot guarantee guarded dry-run; A deployment key is leaked by the CLI                                                                       | `I/code/resolve_test.go:62`, `I/code/resource_protocol_test.go:236`, `I/code/runner_test.go:79`; unverified versions/settings fail before execution and output is redacted.                                                                                                                    |
| Workspace and source fingerprint verification | A saved plan no longer matches the workspace; Generated bindings change during validation                                                                   | `E/code_deployment_test.go:163`, `I/code/snapshot_test.go:27`, `provider/tests/cli-workspace/stage_test.go`; plan consistency, isolated generation and non-looping generated outputs verified.                                                                                                 |
| Controlled live acceptance tests              | Live testing is not enabled; A live test fails partway through; Code deployment is accepted                                                                 | `I/acceptance/run_test.go:30,112,183,235`, `provider/tests/acceptance/code_deployment_test.go`, `docs/acceptance.md`; guards/ownership/cleanup/bounds fixture-tested. Real deployed-function behavior and cleanup after an actual live failure are **NOT VERIFIED**, since acceptance skipped. |
| Privileged acceptance is isolated             | Integration approval is unavailable                                                                                                                         | `S/workflow-policy.test.mjs`, `I/acceptance/run_test.go:55`, `I/operations/team_creation_protocol_test.go:12`; dispatch/branch/protected-environment/explicit-scope gates and unconditional team-creation restriction, with no fabricated restricted live pass.                                |
| Go and TypeScript quality gates               | A TypeScript lint violation is introduced; Generated code is excluded from style rules                                                                      | `S/quality.test.mjs`, `docs/quality.md`, `.oxlintrc.json`, `.golangci.yml`, `.prettierignore`; deliberate violations fail while generated code remains compiled and regeneration checked.                                                                                                      |
| Deterministic generation and coverage gates   | Upstream operation mapping is stale                                                                                                                         | `I/contract/check_test.go:26,69`, `I/contract/check_edges_test.go:21`, `S/support-matrix.test.mjs`; missing/stale artifacts/mappings/evidence/coverage fail without rewriting source.                                                                                                          |
| Cross-platform package validation             | A packed package omits a required file; A matching plugin cannot be acquired                                                                                | `S/package-policy.test.mjs:32`, `E/project_test.go:69`, `S/plugin-fixture-check.mjs`; omissions, disabled unexpected acquisition and checksum mismatches fail. Native fixture acquisition passes; real release-host availability is **NOT VERIFIED**.                                          |
| Honest release evidence                       | Ordinary and live checks have different outcomes                                                                                                            | `S/acceptance-report.test.mjs`, `docs/native-verification.md`, `docs/release.md`, `provider/api/operations.json`; successful offline gates and 0-passed/9-skipped live cases remain distinct, with candidate metadata explicitly not an attestation.                                           |

## Design and pattern review

- Direct typed HTTP calls and operation accounting use the pinned unmodified
  contract plus reviewed normalization; there is no platform SDK dependency.
- Provider runtime/client state is per configuration instance. Read functions,
  reconciled resources, operation receipts and code receipts remain separate.
- Stable string identities and explicit setting modes avoid precision loss and
  unmanaged-value adoption. Partial identities and successful release evidence
  survive failures instead of authorizing automatic mutation replay.
- Credential ownership is scoped/identity-bound; secret preservation,
  metadata-only import, OAuth rejection and bootstrap protection agree with the
  design. Visibility/name checks do not promise global reservations.
- Code execution uses reviewed source snapshots, copied installed dependencies,
  canonical physical paths and isolated credentials/environment. Preview default
  is safe; opted dry-run is executable trusted tooling, not a sandbox.
- Public release metadata agrees across schema/SDK/native candidates.
  `provider/internal/releaseconfig/`, generation, handwritten tests and
  Node.js-only public packaging follow the existing repository patterns.
- Native CI actually executed the full ordinary suite; it did not replace
  unsupported platforms with cross-compilation or count acceptance skips as
  passes. Native payload checksums match downloaded artifacts.

**Final assessment:** the requirement review is complete with the explicit
hosted/live restrictions above. The hosted acquisition task is a critical
completion blocker; actual host acquisition and live behavior remain not
verified. Do not archive as fully complete or declare publication readiness.
