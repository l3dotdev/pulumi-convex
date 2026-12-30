# Create a project and backend

This example creates a Convex project and a default production deployment in
`aws-eu-west-1`. It exports the project ID, deployment name, URL and default
status. It does **not** deploy application code.

## Try it

Follow the [shared setup](../README.md#running-an-example), then run these commands
from this directory:

```sh
pulumi stack init dev
pulumi config set teamId YOUR_TEAM_ID
pulumi config set --secret accessToken
pulumi preview
```

Review the preview and your Convex plan before running `pulumi up`.

Both resources are protected by default. `pulumi config set protect false`
removes that protection on the next apply; use it only when you intend to allow
replacement or deletion.

## What to watch out for

- **Project deletion cascades.** Convex deletes every deployment in the project,
  not just those in this stack.
- Changing region replaces the backend. Keeping a unique reference or default
  deployment slot can require deletion first, with downtime and data-loss risk.
- Moving a backend between projects requires explicit `allowProjectTransfer`
  consent and a same-team destination. Transfer and region replacement must use
  separate applies.
- Import a project using its decimal API ID, and a cloud deployment using its
  server-generated name—not its numeric metadata ID. Import isn't a backup.

See [projects](../../docs/project.md), [deployment settings and transfers](../../docs/deployment.md)
and [import identities](../../docs/import-identities.md) for details.

This exact example has offline engine coverage. The
[scoped live results](../../docs/live-verification.md) describe the separate
resource-level live tests.
