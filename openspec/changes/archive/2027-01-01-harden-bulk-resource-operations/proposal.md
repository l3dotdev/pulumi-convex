# Proposal

## Why

Creating more than 50 Convex resources in one update has produced default-environment-variable write failures with HTTP 500 and an uncertain remote outcome, requiring another `pulumi up`. The provider currently has no shared request scheduling and sends one write plus one verification read per variable, so bulk configuration needs bounded traffic and safe reconciliation without assuming these errors are rate limits.

## What Changes

- Add per-provider Management API request concurrency and pacing controls with conservative defaults, shared HTTP 429 cooldown, and cancellation-aware waiting.
- Coordinate default-variable mutations per project so independent Pulumi resource operations do not issue competing writes to the same project.
- Add bounded micro-batching for non-propagating default-variable creates and updates, using the existing `changes[]` endpoint while preserving individual tuple ownership. Enable aggregation only after recording upstream contract evidence; scheduling and reconciliation must remain usable without it.
- Reconcile ambiguous default-only create/update outcomes through bounded exact-tuple reads, without automatically repeating the mutation. Preserve the known resource identity and recovery state when confirmation is unavailable.
- Distinguish an accepted propagation submission from an uncertain submission. Matching a default value must not be treated as proof that an asynchronous rollout was submitted, and refresh/reapply must not silently repeat an uncertain rollout.
- Add offline stress and Pulumi engine coverage for 100+ variables, applied-then-500 responses, shared throttling, cancellation, partial batch outcomes, and no-change reapply.
- Document tuning, recovery, and the distinction between HTTP 429 throttling and the reported HTTP 500. Do not promise that an unobservable ambiguous outcome always completes in one update.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `management-api`: Bounded shared request admission, provider isolation, and shared throttling cooldown without broadening mutation retry policies.
- `deployment-configuration`: Per-project mutation coordination, safe default-only batching, ambiguous create/update reconciliation, and preservation of propagation-submission uncertainty.

## Impact

- Management client and retry integration in `provider/internal/management/`; provider configuration in `provider/internal/configuration/`.
- Default-variable lifecycle, state, diff behavior, and coordination in `provider/internal/resources/`.
- Additive provider configuration and recovery outputs, reflected in `provider/schema.json` and generated SDK artifacts. Existing resource tokens, tuple identities, secret classification, and propagation opt-in remain unchanged.
- API evidence and operation inventory under `provider/api/`; fixture and engine tests under `provider/internal/` and `provider/tests/engine/`.
- `docs/configuration.md`, `docs/management-client.md`, and default-variable documentation/examples where recovery behavior is described.
- No new upstream endpoint, process-global credential registry, external service, or generic mutation replay. Code deployment through the Convex CLI is outside this change.
- Propagating mutations and deletes remain unbatched. Their requests still benefit from admission control and project coordination. Cross-process coordination and exactly-once asynchronous rollouts are out of scope.
