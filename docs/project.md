# Project resource

The first native resource is `convex:index:Project`. It has local unit,
HTTP-contract, provider-protocol, and real-engine lifecycle, no-op, drift,
import, and cascade-fixture tests. A separately gated live Project case exists
but has **not been run**; the full SDK is not ready for publication. The cascade
fixture models documented API behavior and is not evidence of a live deletion test.

- `name`: required project display name; updates in place.
- `teamId`: optional explicit decimal ID, otherwise the provider convenience
  default; changing it replaces the project rather than attempting a team move.
- `slug`: optional managed slug, applied by PATCH after a project ID is known.
  Omission leaves the generated/existing slug unmanaged.
- `tags`: optional managed set, normalized by sorting/deduplication. `[]` clears
  tags; omission preserves existing remote tags.

Create never requests an implicit deployment. Cloud deployments belong to
separate resources. Outputs use authoritative API metadata and retain integer
IDs as decimal strings, not JavaScript numbers.

Import uses a canonical nonnegative decimal project ID. Import reconstructs name,
team, slug, and tags. Refresh of an already managed project preserves which
optional slug/tag inputs were managed. Forbidden access is an error, not absence.

If create succeeds but a later slug patch/read fails, the provider reports
partial initialization with the known identity. Reconciliation updates/reads that
project rather than issuing another create. A lost initial creation response can
still have an uncertain outcome without a known ID: inspect remote state before
intentionally retrying. No provider-level mutation replay is performed.

## Deletion is broader than the stack graph

Convex project deletion also removes its deployments, including deployments not
individually owned by the stack. Use Pulumi resource protection for valuable
projects and review cascades before removing protection. Already-missing projects
can be deleted idempotently; permission errors remain failures. Soft deletion and
the API's seven-day recovery window are not a backup or automatic rollback.
