# Default environment variables

`convex:index:DefaultEnvironmentVariable` owns exactly one project, deployment
type, and variable name. Create/update upserts that tuple; deletion sends an
explicit null for that tuple only. An empty string is a valid value, not deletion.
The same name for another deployment type remains independently owned.

Writes are coordinated per project within a configured provider. At most one
default-variable write request is in flight for that project; other projects
can progress through the provider's shared concurrency and pacing limits.
Separate providers/processes do not coordinate. Propagation submissions and
deletes remain individual requests with their original tuple scope. Set
`defaultVariableBatchSize: 1` to keep default-only upserts individual as well.

## Bulk writes

Compatible pending default-only creates/updates for distinct tuples in one project
can share the existing changes-array request. Collection waits at most 10 ms and
is bounded by `defaultVariableBatchSize` (default 20, maximum 50) and a 256 KiB
encoded aggregation target. A single larger value uses an individual request
without truncation. Size 1 disables collection/aggregation. These are provider
controls, not documented upstream quotas; see [batching evidence](../provider/api/evidence/default-variable-batching.md).

Every resource keeps its own identity, filtered verification read, secret value,
and result. Repeated intents for the same tuple are not deduplicated. Propagation
and deletes are never aggregated. A canceled unsent member is removed, while
cancellation after dispatch does not retract it or cancel live peers.

A failed batch is not assumed atomic or rolled back. Ambiguous results are
reconciled independently per tuple; the batch is never automatically resubmitted.
Confirmation reads still generate traffic and use shared request limits.

For an explicit provider, a conservative configuration is:

```ts
const provider = new convex.Provider("bounded", {
  maxConcurrentRequests: 5,
  requestsPerSecond: 5,
  defaultVariableBatchSize: 20, // Use 1 to keep writes individual.
  requestTimeoutSeconds: 60,
});
```

The normal secret credential configuration/environment fallback still applies.
Pass `{ provider }` to each variable resource. For larger queues, increase the
logical timeout before raising request rates; a concurrency cap alone does not
bound requests per second. Raising `maxRetries` does not enable mutation replay.

Values are always secret inputs/outputs, including refresh and import. Do not
put values in variable names, import IDs, logs, or stack exports without secret
classification. Protect access to the Pulumi state backend.

Import uses:

```text
v1/default-variable/<canonical-project-id>/<dev-prod-preview-custom>/<escaped-name>
```

The name uses the shared canonical percent-escaped identity grammar. Import reads
the remote value and reconstructs one tuple, even if the API coalesces a shared
value across multiple deployment types. Name, type, or project changes replace;
value changes update in place.

Reads submit the API's exact name/type filters and verify returned membership.
A complete empty result normally means absence, except while a checkpointed
upsert remains uncertain. A confirmed missing project means absence. Forbidden,
transient, duplicate-tuple, or incomplete responses remain errors.

The pinned endpoint has a paginated-looking response but no verified cursor
request parameter. The provider rejects unexpected `hasMore: true` rather than
inventing a cursor, accepting an incomplete value, or claiming the tuple is
missing. See [official-source evidence](../provider/api/evidence/default-variable-pagination.md).
Other endpoints with verified cursor inputs retain their pagination behavior.

Defaults normally affect **future** deployments. They are not resources for
managing the environment of an already running deployment. Ordinary mutations
send `applyToExistingDeployments: false`. A successful default update does not
mean existing backends have adopted it.

Set `applyToExistingDeployments: true` to explicitly submit asynchronous upsert
or deletion on existing cloud deployments of the selected type. This can
overwrite/delete their current values. Changing false to true submits one
rollout even if the default value is unchanged; an unchanged apply does not
resubmit it. Disabling the flag only updates local policy, without a rollout.
Refresh preserves explicit intent but never invents consent from remote
metadata. Import is read-only and defaults to no propagation.

Deletion uses the last checkpointed policy. With propagation enabled, deleting
an already-absent default still submits the scoped deletion while its project
exists, so running deployments can be affected as explicitly requested.
Without opt-in, already-absent tuples perform no write. A missing parent is
idempotent in either mode.

Submission is not readiness: the provider does not poll every deployment, does
not claim all deployments have converged, and does not automatically re-run a
rollout during refresh or unchanged apply. Inspect remote state before retrying
an uncertain mutation.

Upsert responses are bodyless. A follow-up read confirms metadata; if it fails,
partial state retains the known tuple and marks metadata incomplete. Repair
reads first and does not blindly repeat a successful upsert. An unchanged apply
does not write.

## Ambiguous writes and recovery

HTTP 500 is a server failure, not proof of rate limiting or rollback. For a
default-only create/update, the provider attempts at most five exact-tuple
recovery reads within five seconds and the remaining caller deadline. These
reads use the normal request scheduler and read retry limits. A complete matching
value establishes default-only convergence without another write. Incomplete,
forbidden, absent, or mismatching observations do not prove success.

If confirmation is unavailable, partial state retains the deterministic ID,
`mutationOutcome: "defaultPending"`, and secret `pendingValue`. An update keeps
its last confirmed value when available. Refresh preserves pending intent when
the tuple is temporarily absent in an existing project and clears it when the
intended value is confirmed. A later explicit apply reads before deciding whether
a default-only write is needed. No automatic HTTP write replay is enabled.

For propagated creates/updates with an ambiguous submission, the marker is
`propagationUncertain`. A matching default value cannot prove a rollout was
submitted; unchanged apply reports recovery guidance and sends no new rollout.
An accepted submission followed by a failed metadata read remains distinct and
does not acquire this marker.

To explicitly relinquish unresolved rollout intent:

1. Set `applyToExistingDeployments: false` and apply. This reconciles only the
   default and clears the local uncertainty; it neither submits nor cancels a
   rollout.
2. Only after that checkpoint is saved, deliberately change false to true if a
   new rollout is wanted. **The earlier uncertain rollout may also execute.**

Delete errors cannot checkpoint newly discovered uncertainty through the current
Delete RPC. Deletes are not automatically repeated within the call, but inspect
the remote scope before explicitly retrying `pulumi destroy`. Exactly-once
rollouts/deletes across invocations or process crashes are not guaranteed.

The recovery outputs are additive and existing healthy resource IDs do not
change. Older checkpoints without them do not invent historical submission
evidence. Reconcile or explicitly acknowledge pending outcomes before downgrading
to a provider version that does not understand these outputs.
