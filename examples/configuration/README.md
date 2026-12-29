# Defaults, domains, and supported import

This program consumes the generated public SDK through an explicit provider.
It creates a protected project, one **production-only** secret default, a
non-default production backend, and an optional custom-domain attachment.
The backend explicitly depends on the default so future-deployment inheritance
does not race default creation.

## Setup and safety

From the repository root, run `pnpm install --frozen-lockfile` and `pnpm build`.
Select a stack in this directory and configure `teamId`, secret `accessToken`,
and secret `defaultValue` using `pulumi config set` (`--secret` for both secrets).
Review `pulumi preview` before any separately authorized live apply. Until
release-host packaging is ready, explicitly install the matching candidate
native plugin. This example does not install or run the application Convex CLI.

Protection defaults to true on every resource. Set `protect: false` only for a
disposable fixture or explicitly reviewed destruction. Project deletion has a
remote cascade beyond the stack graph.

## Default versus running-deployment variables

`EXAMPLE_API_TOKEN` is owned only for this project and `prod` type. A same-named
development default is a separate tuple. The value remains secret and is not
exported by this example. Changing it normally affects **future** deployments,
not the environment of a running backend.

The `applyToExistingDeployments` configuration defaults to false. Explicitly
enable it only to authorize asynchronous overwrite/deletion on existing cloud
deployments of the selected type. Enabling it submits one rollout; unchanged
applies and refresh do not repeatedly submit it. Submission is not proof that
all running deployments have converged. Review the checkpointed policy before
deleting a variable resource.

## Attachment versus DNS

Set `domain` only to a hostname you own and authorize for this backend.
The resource attaches it to `convexCloud` API traffic. It does **not** create
DNS records, own a DNS zone, or automatically trigger DNS revalidation during
preview/refresh. Configure DNS separately following Convex's instructions.
`domainVerified` reflects API metadata, not a readiness guarantee.

Changing destination/deployment for the same hostname can require
delete-before-create downtime. Changing to an independent new hostname can
use create-before-delete. No implicit takeover is performed.

## Import mode

Optional configuration keys select standard Pulumi resource imports:

| Configuration key         | Expected identity                                         |
| ------------------------- | --------------------------------------------------------- |
| `projectImportId`         | Canonical decimal project ID                              |
| `defaultVariableImportId` | `v1/default-variable/<project-id>/prod/EXAMPLE_API_TOKEN` |
| `deploymentImportName`    | Server-generated cloud deployment name                    |
| `domainImportId`          | `v1/domain/<deployment>/convexCloud/<canonical-hostname>` |

All declared arguments must match the objects you intend to import:
set `projectName` to the existing project name, use the matching team/project,
set secret `defaultValue` to the current value, and choose a backend whose
reference/region/type/default status match the program. A domain import also
requires `domain`. Do not put a value or deploy key in an import ID.

Import reads existing objects; it does not submit a rollout or manage DNS.
Imported secret values remain encrypted in state. Remove import configuration
after the initial import, then verify a no-change preview. Do not import shared
production infrastructure into disposable acceptance stacks.

## Offline evidence

Engine tests preview this exact TypeScript program against local fake APIs in
both creation and import modes, with synthetic secrets, a private local plugin,
and zero API writes. Fixture-only `endpoint`/`insecureDevelopment` overrides
do not change the production HTTPS defaults.

See [default-variable lifecycle](../../docs/default-environment-variable.md),
[custom domains](../../docs/custom-domain.md), and
[import grammar](../../docs/import-identities.md).
