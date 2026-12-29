# Read-only discovery

This generated-public-SDK example reads an existing team's project and
deployment metadata. It creates only a Pulumi provider object: no projects,
deployments, credentials, or role assignments are created or changed.

From the repository root, install/build with `pnpm install --frozen-lockfile`
and `pnpm build`. Install the matching native candidate plugin explicitly
until release packaging is ready. Select a stack here and configure:

```sh
pulumi config set --secret accessToken
pulumi config set teamId <canonical-decimal-team-id>
pulumi config set teamIdOrSlug <team-id-or-slug>
pulumi config set projectSlug <existing-project-slug>
pulumi config set deploymentName <existing-deployment-name>
pulumi preview
```

Preview **does read remote metadata** when inputs are known. This program has
ordinary Promise and dependency-aware Output functions, always routed with
`{ provider }`; it does not fall back to a global client or bootstrap identity.
Authorization and member-scoped visibility remain the API's responsibility.
Not every credential family is permitted for every endpoint.

IDs are strings, including `0` and IDs beyond JavaScript's exact-number range.
Deployment results have `kind` plus exactly one `cloud` or `local` payload.
Local port/device/activity metadata is not converted into a cloud URL or ID.
Optional API null/absent values become absent optional outputs; false remains
false.

Paginated functions return **one page**, with `pagination.hasMore` and an
available `nextCursor`. Feed that cursor into the same function/scope/filter
set for another page. The example does not exhaust pages or promise a
cross-page snapshot. Project deployments, local deployments, classes, and
regions expose no invented cursor controls.

`getProjectDeployment` and its slug variant require exactly one of `reference`,
`defaultProd: true`, or `defaultDev: true`. No selector guessing or mutation
occurs on a missing/forbidden lookup. Deleted-object queries only report
recovery deadlines/reasons; they never perform recovery.

The exact program compiles and runs preview/apply against local fixtures with
zero Management API writes. It has not been live-verified.
See [discovery semantics](../../docs/discovery.md).
