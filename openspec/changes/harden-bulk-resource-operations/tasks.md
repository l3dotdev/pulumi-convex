# Tasks

## 1. Contract evidence and bulk fixtures

- [x] 1.1 Record multi-change default-variable request evidence, success semantics, provider size bounds, and unknown atomicity in `provider/api/evidence/`; verify references against the pinned contract and authorized upstream source/docs, without performing live writes, and explicitly record whether the aggregation gate passes.
- [x] 1.2 Extend default-variable fixtures to track individual tuple changes separately from HTTP requests and optionally apply all, some, or no changes before returning HTTP 500 or losing the response; verify standalone fixture tests reproduce committed-error and partial-batch observations without asserting upstream atomicity.
- [x] 1.3 Add controlled clock/wait and transport instrumentation for start times, open bodies, peak concurrency, and response phases; verify deterministic fixture tests can detect excess concurrency/rate and distinguish cancellation before and after dispatch.

## 2. Shared admission control and configuration

- [x] 2.1 Add validated `maxConcurrentRequests`, `requestsPerSecond`, and `defaultVariableBatchSize` configuration/options with the defaults and evidence gate in `design.md`; verify config tests cover defaults, explicit providers, strings, nonfinite/out-of-range values, unknown preview values, and zero network access during checks.
- [x] 2.2 Implement per-client admission with paced FIFO-ready starts and permits held through response closure; verify management tests cover 100+ waiters, bodyless/error paths, exactly-once close, retry re-admission, no permit held during backoff, and independent providers.
- [x] 2.3 Integrate 429 shared cooldown and bounded raw-call contexts while preserving `Call` deadlines; verify seconds/date guidance, malformed/missing guidance, concurrent cooldown extension, guidance beyond the retry maximum, and expiration without early dispatch.
- [x] 2.4 Preserve reviewed unsent-versus-dispatched evidence through guarded-client errors, `Decode`, and `Call`; verify cancellation before admission/dispatch sends nothing and is not uncertain, whereas cancellation after dispatch remains uncertain, with no secret diagnostics or leaked permits.
- [x] 2.5 Update `docs/configuration.md` and `docs/management-client.md`, regenerate provider schema and SDK inputs, and verify `pnpm generate:check`, configuration/schema tests, and documentation agree that limits are provider defaults rather than measured Convex quotas and that mutation retries remain disabled.

## 3. Per-project default-variable coordination

- [x] 3.1 Add runtime-owned project coordination for all default-variable writes, initially using individual requests; verify unit tests prove one in-flight project write, progress across projects/providers, preserved tuple ordering, and no accidental merging of duplicate tuple intents.
- [x] 3.2 Integrate create, update, delete, and propagation paths with cancellation-aware queueing and idle coordinator cleanup; verify tests cover queued cancellation, in-flight completion, reconfiguration isolation, no retained workers/secrets, and unchanged preview/no-op behavior.
- [x] 3.3 Document project-local scope and unbatched propagation/deletion behavior alongside default-variable usage; verify existing lifecycle and propagation tests pass with batch size 1 and confirm other deployment types and unmanaged tuples remain untouched.

## 4. Ambiguous-outcome recovery and checkpoint state

- [x] 4.1 Add bounded exact-tuple reconciliation for ambiguous default-only creates and updates without a second mutation; verify applied-then-500, delayed visibility, mismatch, absent tuple, forbidden read, pagination ambiguity, deadline, and cancellation tests obey the five-read/five-second outer budget and normal shared admission.
- [x] 4.2 Return known identity plus partial recovery metadata for unresolved dispatched creates/updates and add optional `mutationOutcome` and secret `pendingValue` outputs; verify protocol tests retain IDs and last confirmed update values, keep pending values secret, and do not manufacture state for work canceled before dispatch.
- [x] 4.3 Teach Diff, Read, and Update to reconcile pending intent, preserve temporarily absent pending tuples, clear confirmed default-only recovery, and handle old checkpoints without invented evidence; verify no-change recovery sends no write and a confirmed missing parent remains distinguishable from transient absence.
- [x] 4.4 Separate uncertain propagation submission from accepted submission with failed metadata reads; verify matching values and unchanged reapply never clear or replay uncertain rollout intent, while existing accepted-submission recovery tests continue to pass.
- [x] 4.5 Implement the explicit disable-propagation acknowledgement transition without issuing or canceling a rollout; verify tests require a checkpointed false-to-true transition for a subsequent deliberate submission and retain guidance about possible earlier rollout execution.
- [x] 4.6 Document default-only recovery, propagation acknowledgement, Delete RPC limitations, and downgrade cautions; regenerate output schema/SDK and verify protocol/schema tests plus `pnpm generate:check` preserve tuple IDs, optional-field compatibility, and secret annotations.

## 5. Evidence-gated default-only micro-batching

- [x] 5.1 Implement bounded same-project default-only upsert aggregation after task 1.1 establishes eligibility, with a 10 ms collection window, configured entry cap, and encoded aggregate-size cap; verify batching tests cover timed flush, full flush, byte flush, large individual-value fallback, and no dependency on all stack resources arriving.
- [x] 5.2 Implement per-member cancellation and completion without letting one member cancel live peers; verify pre-dispatch removal, post-dispatch uncertainty, all-members cancellation, differing deadlines, and batch cleanup under deterministic tests and the race detector.
- [x] 5.3 Route successful batch entries through normal filtered verification and ambiguous entries through individual recovery; verify mixed confirmed/unconfirmed outcomes, lost responses, unchanged tuple ownership, and zero automatic batch resubmissions.
- [x] 5.4 Replace fixture assertions that equate ownership with exactly one change per HTTP request with per-tuple ownership assertions; verify propagation/deletion stay individual, a batch size of 1 preserves the fallback path, and repeated tuple intents are never deduplicated.
- [x] 5.5 Update API operation inventory evidence/restrictions and batching documentation without broadening mutation retry policy; verify contract checks and docs expose the verified gate, config fallback, and lack of assumed atomicity. If evidence is insufficient, keep aggregation disabled and explicitly report the batching implementation gate as blocked rather than marking unimplemented behavior complete.

## 6. Bulk Pulumi engine coverage

- [x] 6.1 Add an engine program creating at least 100 independent default-variable resources, exercising batching enabled and disabled; verify one apply, read-only refresh, mutation-free unchanged reapply, encrypted outputs/checkpoints, and preservation of unmanaged tuples at default request limits.
- [x] 6.2 Add engine cases where default-only changes commit before HTTP 500 and where only some batch entries become observable; verify committed entries recover in the same apply without duplicate changes and unresolved entries retain individual partial identities and encrypted pending values.
- [x] 6.3 Add engine coverage for provider restart/refresh/reapply of uncertain propagation, explicit acknowledgement, and accepted submission followed by failed reads; verify no hidden rollout replay and correct pending-state preservation in actual checkpoints.
- [x] 6.4 Extend bulk fixture verification to record request counts, pacing, open-request maxima, queue cancellation, and single-project serialization; verify the recorded evidence distinguishes request reduction from rate-limit protection without asserting a real Convex quota.
- [x] 6.5 Update `docs/testing.md` and relevant recovery examples with the offline bulk/500 scenarios and safe tuning; verify documented commands target fixtures and do not require or create live infrastructure.

## 7. Integration verification

- [ ] 7.1 Run `pnpm test`, `pnpm test:race`, and `pnpm test:engine`; verify all existing no-replay, provider-isolation, configuration, lifecycle, and new bulk suites pass without live credentials, or report environment blockers explicitly.
- [ ] 7.2 Run `pnpm generate:check`, `pnpm contract:check`, `pnpm typecheck`, `pnpm test:sdk`, `pnpm lint`, and `pnpm format:check`; verify generated inputs/outputs, API evidence, SDK compatibility, and formatting are consistent with the implementation.
- [ ] 7.3 Map every delta requirement/scenario to test or recorded evidence and run `openspec validate harden-bulk-resource-operations --strict`; verify no batching support or single-run recovery claim exceeds the evidence, and no application changes fall outside this plan.
