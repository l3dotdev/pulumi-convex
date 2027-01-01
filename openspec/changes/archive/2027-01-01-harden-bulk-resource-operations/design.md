# Design

## Context

See `proposal.md` for motivation and the two delta specs for behavioral requirements. The reported failure names the POST operation and carries HTTP 500, `InternalServerError`, and mutation uncertainty. It does not establish an HTTP 429 limit, a numeric upstream quota, or a particular server-side contention mechanism.

Relevant implementation constraints:

- `configuration.Runtime.Configure` constructs one `management.Client` per configured provider, reused by resources and invokes.
- `management.Client.Do` validates the destination and attaches authentication, then calls an unrestricted `http.Client`. Response decoding closes bodies and protects diagnostics.
- `management.Call` provides a logical timeout and bounded retries, but only catalogued GET operations can retry. The operation inventory and contract checks deliberately reject generic mutation retries.
- Default-variable creation sends one change in `changes[]`, then performs a filtered GET. Update can add a pre-read. Existing tests deliberately assert one change per request.
- Creation knows its deterministic tuple identity before sending, but currently discards it on write error. `MetadataComplete` expresses default metadata completeness, not whether an asynchronous propagation submission was accepted.
- Existing propagation tests protect explicit opt-in and prohibit replay after an accepted write followed by a failed read. The new recovery path must preserve that distinction.
- The pinned upstream request shape supports arrays, but does not document maximum batch size, atomicity, or per-item failure reporting. Those properties cannot be invented from fixture behavior.

This design is cross-cutting and changes request scheduling and checkpoint recovery, so a design artifact is required.

## Goals / Non-Goals

**Goals:**

- Put traffic control below resource-specific logic, while keeping batching specific to the one verified array endpoint.
- Reduce same-project write contention independently of batching.
- Resolve observable default-only outcomes in the original update without repeating a possibly committed write.
- Make unresolved creates/updates recoverable through Pulumi state, with explicit handling for propagation uncertainty.
- Keep scheduling, request dispatch, batch membership, and response completion independently testable.

**Non-Goals:**

- Discovering or claiming Convex's unpublished Management API quotas.
- Generic HTTP mutation retries, automatic 429 write replay, or treating every 500 as throttling.
- Batching deletions or propagation requests; caching broad list responses in place of exact-tuple reads.
- Coordination across processes, stacks, or separately configured providers, including providers that happen to use the same credential.
- Exactly-once rollouts, durable state across a crash before Pulumi receives a partial response, or a new durable receipt protocol for failed Delete RPCs.
- Scheduling Convex CLI code deployment through the Management API client.

## Decisions

### 1. Add one admission controller per management client

Own the controller with the configured client, not a package-global credential map. Add these provider inputs and mirror their validated values into management options:

| Input | Proposed default | Validation |
| --- | --- | --- |
| `maxConcurrentRequests` | 5 | Integer 1-64 |
| `requestsPerSecond` | 5 | Finite number 0.1-100 |
| `defaultVariableBatchSize` | 20 after verification; otherwise 1 | Integer 1-50, with values above 1 rejected if aggregation is not verified |

These are provider safety/tuning choices, not assertions about Convex limits. A batch size of 1 explicitly disables aggregation. Do not provide an unbounded-concurrency escape hatch in this change.

Enforce admission at the guarded HTTP boundary so resource calls, invokes, recovery reads, and raw generated requests cannot accidentally bypass it. Apply a FIFO-ready queue, a cap on outstanding requests, and minimum spacing between request starts without a large initial burst. Waiters are lightweight caller-owned state rather than spawned goroutines per queued request.

An admitted permit remains held until its response body closes, or is released immediately on a transport error or bodyless response. Wrap body closure with an exactly-once release. Do not hold a permit while retrying, reconciling between reads, collecting a batch, or waiting for a project turn.

Keep `Call`'s logical deadline around all attempts. Raw guarded calls also receive a bounded context, with cancellation released after response completion. Queueing consumes the applicable timeout; it does not start a fresh timeout when the request finally gets a slot.

**Alternative rejected:** only cap HTTP connections or only cap Pulumi resource concurrency. Neither controls request rate or provides consistent protection for invokes and recovery reads.

### 2. Share cooldown on 429, not speculative 500 throttling

On receiving 429 headers, update the client's next-admission time before waking any waiter. Parse Retry-After seconds and HTTP dates using bounded arithmetic. Use the later of existing cooldown and new valid guidance. If guidance is absent or malformed, use the configured bounded jittered backoff. Valid guidance is never shortened to the retry maximum; waiting callers can time out instead.

Requests already in flight are not recalled. Every safe-read retry re-enters admission after closing its previous body. A 429 write contributes to cooldown but still returns its operation-aware failure without automatic replay. HTTP 500 does not update a supposed rate-limit budget; normal pacing and project coordination already apply.

Represent admission failure as a reviewed internal unsent outcome. Extend error classification so a mutation canceled before dispatch is not labeled uncertain, while cancellation after transport dispatch remains conservative. A permit alone does not prove a send occurred.

**Alternative rejected:** raising `maxRetries` or retrying all POST failures. Neither establishes whether a mutation committed, and propagation can have effects beyond the default's value.

### 3. Coordinate all default-variable writes per project

Add a provider-runtime-owned default-variable coordinator, isolated by its client and indexed by canonical project ID. It accepts mutation intents from resource RPCs and executes at most one write request for a project at a time. Different projects can progress concurrently through the shared admission controller.

Do not hold the project queue mutex during HTTP operations or while awaiting a resource's confirmation reads. Ensure operations targeting the same exact tuple are not merged, reordered, or allowed to overlap an unresolved earlier intent. Separate Pulumi resources declaring the same tuple do not gain shared ownership through the coordinator.

Project coordinators are created on demand and removed when idle; use request contexts and short-lived workers rather than a permanent background loop. Reconfiguration creates a fresh client/controller without transferring credentials or pending work. Existing calls retain their original snapshot until completion or cancellation.

**Alternative rejected:** one global mutex. It serializes unrelated projects and still permits high request rates when individual requests are fast.

### 4. Micro-batch only verified default-only upserts

Before enabling batching, record upstream request evidence in `provider/api/evidence/`, including:

- support for multiple distinct tuple changes in one request;
- reviewed practical request-size constraints or conservative provider bounds;
- success-body/status behavior;
- whether atomicity or partial application is documented, explicitly marking unknown properties.

No atomicity guarantee is required: recovery is deliberately per tuple. If basic multi-change support cannot be established, leave aggregation disabled, document the limitation, and do not claim verified batching. Do not send live writes during ordinary offline verification; any live evidence needs separate explicit authorization and dedicated infrastructure.

Collect pending default-only creates/updates from the same provider/project for at most 10 ms, up to the configured entry count and a conservative 256 KiB encoded aggregate size. Flush the first compatible group when full or timed out. Single operations always make progress; never wait for the entire resource graph, a particular Pulumi parallelism, or exactly 50 resources.

The byte cap limits aggregation, not previously accepted individual values: an entry larger than the aggregation target takes the existing individual request path without truncation or a new value-size restriction. The provider entry-count cap is not presented as an upstream limit.

Every batch member carries its original tuple, explicit `applyToExistingDeployments: false`, caller context, and individual completion channel. Exclude canceled members before dispatch and rebuild the body from live entries. Do not deduplicate repeated tuple intents. Propagating writes and deletes use individual requests through the same project coordinator.

Once dispatched, one member's cancellation must not cancel live peers. Use a shared request context bounded by the provider timeout and the latest live member deadline; each member still respects its own deadline. If all members cancel, cancel the shared request. A caller canceled after dispatch receives uncertainty and its known identity, not a claim that its entry was removed remotely. Scope cancellation callbacks to the batch lifetime and release all references after completion.

Valid success establishes acceptance for all submitted default-only entries; each caller retains its normal filtered read to establish metadata. An ambiguous failure fans out to separate recovery paths. Never resend the batch or infer rollback for unmatched members.

**Alternative rejected:** introduce a collection resource owning every variable. That changes ownership and adoption semantics and is unnecessary to protect existing per-tuple resources.

### 5. Reconcile ambiguous default-only creates and updates without replay

Use the existing structured `Failure.Uncertain` classification, augmented with dispatch evidence, rather than treating every validation, authorization, or unsent error as an ambiguous mutation.

For a dispatched default-only upsert with an ambiguous outcome:

1. Retain the deterministic ID and the pending requested value, marked secret.
2. Read only the exact name/type tuple, retaining the existing complete-pagination and duplicate-detection requirements.
3. If its authoritative value matches the requested value, finish with confirmed default metadata.
4. Otherwise allow at most five recovery reads with exponential jitter, bounded by 5 seconds and the remaining caller deadline. Each read also uses the normal Management API retry budget and shared scheduler; the outer recovery deadline bounds their combined duration.
5. Stop on terminal authentication/authorization/contract errors, cancellation, or the budget. Return known identity and partial recovery metadata, preserving the original safe failure category and unresolved outcome.

An absent or different tuple during that window is not proof that the write never committed. Never turn observation failure into another write inside this recovery loop. A value that already matched before the attempt is sufficient to establish default-only convergence, but says nothing about propagation.

**Alternative rejected:** retry the apparently idempotent upsert on 500. Read-back can establish the desired default without replay, whereas the same endpoint can also submit asynchronous rollouts.

### 6. Persist pending intent separately from observed default metadata

Extend resource outputs with optional recovery fields:

- `mutationOutcome`: `defaultPending` or `propagationUncertain` when an upsert remains unresolved; absent when no pending outcome remains.
- `pendingValue`: secret intended upsert value, present only while recovery needs it.

Keep `Value` and `MetadataComplete` for their existing meanings. Preserve the last confirmed value on uncertain updates when available; do not substitute an unconfirmed value into supposedly complete metadata. Creation can retain its desired value with `MetadataComplete: false`.

For valid successful propagation responses, preserve existing checkpointed acceptance even if a follow-up read fails; the new uncertain-submission marker is not set merely because metadata is incomplete. On an ambiguous propagated create/update, matching reads can confirm default metadata but cannot clear `propagationUncertain`.

Diff must expose pending recovery work so the engine does not incorrectly skip a pending resource. Read must preserve pending intent when the tuple is temporarily absent in an existing project and must not invent inputs from absence. A confirmed missing parent can still establish that its scoped resource is gone.

For `defaultPending`, later refresh/apply first compares the authoritative tuple to the pending value. A match clears recovery without a write. If a later explicit apply still requires a default-only upsert, it follows normal read-before-write resource behavior; this is not a generic automatic HTTP replay loop.

For `propagationUncertain`, unchanged reapply fails with actionable guidance and sends no rollout. The documented operator acknowledgement is to set `applyToExistingDeployments: false` and apply, relinquishing unresolved propagation intent and reconciling only the default. This does not cancel a previously submitted rollout. After that transition is checkpointed, explicitly enabling propagation again constitutes a new deliberate submission, with a warning that the earlier uncertain rollout might also run.

Delete remains an individually coordinated write with no in-call replay. The current Delete RPC cannot checkpoint a newly discovered uncertainty after returning an error; diagnostics must preserve uncertainty and tell operators to inspect state before explicitly retrying destruction. This change does not claim cross-invocation exactly-once deletes or rollouts.

**Alternative rejected:** reuse `MetadataComplete` as a rollout receipt. It cannot distinguish confirmed submission plus failed read from an uncertain submission plus matching value.

## Risks / Trade-offs

- [Pacing slows unrelated large refreshes] -> Provide documented validated tuning; measure both write-heavy and read-heavy workloads. No claim that defaults match an upstream quota.
- [Queue wait consumes the existing 60-second default] -> Avoid hidden deadline resets; cover 100+ operations at defaults and document increasing timeouts for larger workloads.
- [Batch failure affects several resources] -> Bound aggregation, preserve member identities, and reconcile every tuple independently without assuming atomicity.
- [A batch member times out after dispatch] -> Preserve partial state; do not cancel committed peers or claim canceled work was withdrawn.
- [Verification reads still generate one request per tuple] -> Schedule them consistently; do not replace verified filtered reads with unverified broad-list pagination.
- [A late server commit appears after the recovery window] -> Retain pending state and identity; do not assert absence proves failure or promise one-run recovery.
- [HTTP transport implicitly replays a mutation] -> Retain idempotency-header removal, destination checks, redirect rejection, and existing no-replay contract tests.
- [Recovery fields leak desired values] -> Mark `pendingValue` secret in schema, protocol, and checkpoints; never log tuple values or batch bodies.
- [Older checkpoints cannot describe a historical uncertain rollout] -> Treat absent new fields compatibly; do not fabricate historical evidence or retroactively promise protection.
- [Contention comes from another process or a server defect] -> Scope guarantees honestly to this provider; keep server errors actionable instead of hiding them indefinitely.

## Migration Plan

1. Implement and test admission control plus individual per-project writes first; batch size 1 is a complete fallback path.
2. Add partial-state recovery and additive outputs, including propagation uncertainty, with old-checkpoint and actual Pulumi engine tests.
3. Enable aggregation only when evidence and offline per-member failure tests pass. If evidence is insufficient, retain size 1 and report the unfulfilled batching gate rather than silently enabling it.
4. Regenerate schema and SDK, update the operation inventory's evidence/tests and restrictions without changing mutation retry policy, and document new defaults and operator recovery.
5. Release with unchanged resource tokens and IDs. Existing healthy stacks require no import or resource replacement; provider configuration diffs follow the existing provider replacement convention.
6. Operational fallback is `defaultVariableBatchSize: 1`, retaining scheduler and reconciliation protection. Avoid downgrading a stack with pending recovery metadata until it is reconciled or deliberately acknowledged, because older provider versions do not understand those fields.
