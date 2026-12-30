# Read configuration and access metadata

This example reads key/token metadata, default variables, domains, roles, team
members, invitations and audit events. It creates no Convex resources and makes
no Management API writes.

**Audit-log access requires Pro.** This program queries audits unconditionally,
so the complete example is not suitable for a free account. You can still use
the other SDK queries independently.

## Try it

Complete the [shared setup](../README.md#running-an-example), then configure a
stack in this directory:

```sh
pulumi stack init dev
pulumi config set --secret accessToken
pulumi config set --secret detailsAccessToken
pulumi config set teamId YOUR_TEAM_ID
pulumi config set projectId YOUR_PROJECT_ID
pulumi config set deploymentName YOUR_DEPLOYMENT_NAME
pulumi config set auditFrom START_TIMESTAMP_IN_MILLISECONDS
pulumi config set auditTo END_TIMESTAMP_IN_MILLISECONDS
pulumi preview
```

Use a PAT for `accessToken`. `detailsAccessToken` is a separate team/project
token used only by the token-details query. That endpoint is not a universal
PAT authentication check, so the program doesn't use it to validate the PAT.
Both tokens are secrets; neither is a credential-type label.

Preview performs authenticated reads. Account permissions, plan entitlements
and member-scoped visibility still apply.

## Keep sensitive results secret

Prefer Output functions such as `listDefaultEnvironmentVariablesOutput` when
results contain sensitive values.

Ordinary Promise queries unwrap Pulumi secret markers. This program explicitly
wraps their default-variable, member, invitation and audit results with
`pulumi.secret(...)` before exporting them. Don't log an unwrapped result.

Key/token listings return metadata, not usable credentials. A metadata ID isn't
automatically a supported revocation selector, and an empty member-scoped list
doesn't prove global absence.

## Reading the results

- Default variables apply to future deployments; reads don't propagate them to
  running backends.
- Domain metadata can be pending or verified; reads don't change DNS.
- Listing roles never assigns them to members.
- Paginated functions return one page. Reuse its cursor with the same filters
  when you need more results.
- Audit metadata is secret JSON text so arbitrary numeric IDs retain their
  original precision.

See [discovery semantics](../../docs/discovery.md) for endpoint-specific details.
The complete program has offline engine coverage; it has not been live-run.
