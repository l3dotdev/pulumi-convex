# Project and deployment ownership

This runnable example uses the generated `@l3dev/pulumi-convex` SDK and an explicit
provider. Project creation does not create a backend; the separate Deployment
depends on its project ID. It exposes the exact API-returned regional URL and
default status. This example does not push application code.

From the repository root, run `pnpm install --frozen-lockfile` and `pnpm build`.
For a deliberately authorized live run, select a stack in this directory and set
`teamId` and secret `accessToken` using `pulumi config set` (with `--secret` for the
token), then review `pulumi preview` before applying. The matching candidate
plugin must be installed explicitly until release-host packaging is ready.
Do not run live examples as ordinary tests.

Offline engine tests preview this exact TypeScript program with a private local
plugin/backend, fake API endpoint, and synthetic credentials. The
`insecureDevelopment` and `endpoint` settings exist only for that explicit
fixture override; production keeps HTTPS defaults.

For valuable projects, use the standard Pulumi `protect: true` resource option.
Removing protection should be a deliberate review step. Deleting a Convex project
cascades to **every deployment in that project**, including deployments not
individually owned by the stack. Pulumi graph ownership does not narrow Convex's
remote deletion cascade.

Both resources default to protection in this example; `protect: false` is only
for disposable fixtures or an explicitly reviewed destructive operation.
Deployment region replacement can require delete-before-create downtime when
retaining the same default slot or unique reference.

To move an existing backend, change its `projectId` and explicitly set
`allowProjectTransfer: true` in the resource inputs. Only same-team transfers
are supported; its name remains stable. Perform transfer and region replacement
in separate applies. Do not confuse transfer consent with permission to replace
or delete the backend.

Import identifies a project by its decimal API ID and a cloud deployment by
its server-generated name, never the numeric deployment metadata ID.
Import is not a backup, and
the seven-day soft-deletion recovery window is not automatic rollback. Keep
projects with unrelated production deployments out of disposable test stacks.

See [Project lifecycle](../../docs/project.md),
[Deployment lifecycle/settings/transfer](../../docs/deployment.md),
[identity grammar](../../docs/import-identities.md), and
[acceptance safeguards](../../docs/acceptance.md).
