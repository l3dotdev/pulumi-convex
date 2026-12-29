# Project and deployment recovery

`operations.ProjectRecovery` and `operations.DeploymentRecovery` are explicit
action receipts, not recovered infrastructure owners. Each requires a scoped
target and `executionKey`. Their fixed API calls use the selected provider's
credential and optional team convenience default, with no hidden token discovery
or fallback identity.

## What runs

| Resource                        | Mutation                               | Confirmation reads                                                        |
| ------------------------------- | -------------------------------------- | ------------------------------------------------------------------------- |
| `operations.ProjectRecovery`    | Recover the exact team/project ID      | Read the same project ID and verify its team                              |
| `operations.DeploymentRecovery` | Recover the exact team/deployment name | Read the same cloud name, then read its project to verify the owning team |

Preview, Check and Diff submit nothing. The first real create submits one
catalogued recovery POST, then uses supported GETs to confirm the target.
Unchanged apply and refresh preserve historical receipt evidence without
another recovery or observation request. Changing any action argument or the
execution key intentionally replaces the receipt and submits another action.

Read-only discovery functions can inspect current metadata independently.
Confirmation of a project covers the project itself, **not** a guarantee that
every eligible child deployment recovered or reached an application-ready state.
Deployment confirmation preserves exact metadata IDs and the authoritative
regional URL, not a reconstructed hostname.

## API recovery limitations remain authoritative

- Deleted projects are recoverable for **seven days** before purge.
- The pinned deployment API documents recovery for eligible development and
  production deployments within **seven days**. The API decides eligibility;
  this resource does not promise preview/custom recovery support.
- Custom domains are **not recovered**.
- Deployment expiration is **not restored**.
- If another deployment became the default, the recovered deployment can remain
  **non-default**. `observedIsDefault: false` remains false.

The provider never patches a default or expiration, recreates a custom domain,
transfers a deployment, or creates a replacement project/backend to make a
recovery appear successful. It performs no DNS changes. Rejected, expired,
purged, forbidden or otherwise unavailable recovery remains an API error.
Reviewed status/error codes are retained; raw response messages are not printed
or treated as proof of a specific recovery failure cause.

Inspect `listDeletedProjects` or `listDeletedDeployments` recovery deadlines and
reasons when authorized. Those are separate read-only queries, not implicit
continuation or recovery requests.

## Receipt outcomes and ownership

After exact supported reads confirm the scope/target, the receipt reports
`succeeded`. If the API accepted recovery but observation failed or returned
wrong-scope/local/unusable metadata, partial state retains `submitted`, not
fabricated verified outputs. Same-intent reconciliation does not resubmit the
accepted action merely to repair observation.

Ambiguous mutation failure retains an `uncertain` receipt. Retry/refresh of that
same intent cannot resend the POST or silently convert uncertainty into success.
Inspect remote state before deliberately changing the execution key or target.
State loss or forced replacement can still cause another remote action:
there is no exactly-once guarantee.

Deleting a receipt **does not delete the restored project/deployment** and does
not reverse recovery. Manage any subsequently desired infrastructure separately
through supported resource imports, with explicit ownership/protection review.
Receipt import is unsupported; generated static `get`/`exists` helpers cannot
reconstruct historical receipt state either.

The generated SDK exposes these classes under `convex.operations`, keeping
actions distinct from root read functions and reconciled resources. See
[shared receipt semantics](operation-receipts.md).

## Verification

Protocol tests cover scope/identity validation, provider defaults, unknown
previews, bodyless 200 acceptance, exact confirmation reads, unavailable/expired
window failures, no fallback creation/settings restoration, partial observation,
and uncertain outcomes without replay. Production-plugin engine cases cover
create/no-op/refresh/explicit replacement/destroy, retained restored objects,
window rejection, and accepted-but-unobserved reconciliation.

All results are offline fixtures. The complete
[operation-family example](../examples/operations/README.md) has fixture previews.
Separately gated recovery acceptance cases are present but have not been live-run.
