# Default environment variables

`convex:index:DefaultEnvironmentVariable` owns exactly one project, deployment
type, and variable name. Create/update upserts that tuple; deletion sends an
explicit null for that tuple only. An empty string is a valid value, not deletion.
The same name for another deployment type remains independently owned.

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
A complete empty result or confirmed missing project means absence. Forbidden,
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
