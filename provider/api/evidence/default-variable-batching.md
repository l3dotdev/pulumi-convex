# Default-variable batching evidence

Verified on 2027-01-01 using public, read-only official sources. No credentials,
live reads, or writes were used. This is contract/source evidence, not live
verification of deployment behavior.

## Contract and official usage

The pinned `management-openapi.json` declares
`POST /projects/{project_id}/update_default_environment_variables` with
`UpdateDefaultEnvironmentVariablesArgs.changes`, an array of independently named
and typed changes. A string upserts a tuple; null deletes it. Propagation is
specified per change. Its declared success is HTTP 200 without a response body.

The official CLI at immutable commit
[`135bd67a6c26ee6cc04b85739fa152960e03e459`](https://github.com/get-convex/convex-backend/commit/135bd67a6c26ee6cc04b85739fa152960e03e459),
in [`defaultEnv.ts`](https://github.com/get-convex/convex-backend/blob/135bd67a6c26ee6cc04b85739fa152960e03e459/npm-packages/convex/src/cli/lib/defaultEnv.ts),
implements `update(changes: EnvVarChange[])` by sending a single POST whose body
maps the entire changes array to `{name, deploymentType, value}` items.

The [dashboard adapter at the same commit](https://github.com/get-convex/convex-backend/blob/135bd67a6c26ee6cc04b85739fa152960e03e459/npm-packages/dashboard/src/api/environmentVariables.ts)
also submits the complete typed argument and inspects `args.changes.some(...)`
to describe asynchronous propagation.

## Decision and limits

**Aggregation gate: passed for default-only upserts.** Both the pinned array
contract and official multi-change usage establish this request shape. The
provider can aggregate distinct tuple upserts for one project while preserving
each resource's individual identity and filtered verification read.

The sources do **not** establish a numeric Management API quota, maximum request
size, atomic rollback, or per-item error outcomes. The provider therefore uses
its own conservative caps: 20 entries by default, configurable from 1 to 50,
a 10 ms collection window, and a 256 KiB encoded aggregate target. These are
provider controls, not upstream limits. An oversized individual entry follows
the individual path without truncation. Batch size 1 disables aggregation.

Propagation and deletions remain individual operations. Any ambiguous batch
outcome is reconciled per tuple; no batch is automatically resubmitted and no
atomicity or successful rollback is inferred from a server error.
