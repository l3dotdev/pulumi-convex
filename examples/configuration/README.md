# Configure defaults and a custom domain

This example creates a project, a secret production default variable and a
production backend. You can also attach a hostname you own.

The backend depends on the default variable, so the default is set before the
new backend is created. Resources are protected by default.

## Try it

Complete the [shared setup](../README.md#running-an-example), then configure a
stack in this directory:

```sh
pulumi stack init dev
pulumi config set teamId YOUR_TEAM_ID
pulumi config set --secret accessToken
pulumi config set --secret defaultValue
pulumi preview
```

Optional settings:

| Setting                      | Purpose                                                          |
| ---------------------------- | ---------------------------------------------------------------- |
| `projectName`                | Use a different project display name                             |
| `domain`                     | Attach a hostname you own to the backend's API endpoint          |
| `applyToExistingDeployments` | Apply the default to existing deployments; false by default      |
| `protect`                    | Keep accidental deletion/replacement protection; true by default |

Applying creates real infrastructure. Review cost and ownership first.

## Defaults are not running-deployment variables

The example owns `EXAMPLE_API_TOKEN` for **production** deployments only. A
same-named development default is a separate resource.

By default, a changed value affects future deployments. Setting
`applyToExistingDeployments` to true requests an asynchronous rollout that may
overwrite existing values. A successful request does not mean every backend has
already adopted the change. Unchanged applies don't continually resubmit it.

## A domain attachment does not configure DNS

Set `domain` only to an authorized hostname you own. You'll still need to
configure DNS separately. `domainVerified` reflects Convex's verification
metadata, not a guarantee that the endpoint is ready.

Moving the same hostname to another deployment or destination can require
deletion first. The provider won't take over another attachment silently.

## Import existing resources

The following settings enable Pulumi's standard import option:

| Setting                   | Import identity                                           |
| ------------------------- | --------------------------------------------------------- |
| `projectImportId`         | Decimal project ID                                        |
| `defaultVariableImportId` | `v1/default-variable/<project-id>/prod/EXAMPLE_API_TOKEN` |
| `deploymentImportName`    | Server-generated deployment name                          |
| `domainImportId`          | `v1/domain/<deployment>/convexCloud/<hostname>`           |

The program's arguments must match the objects you're importing, including
`projectName`, the secret `defaultValue`, and the backend's settings. Domain
import also requires `domain`. Remove the import settings after import and
check for a no-change preview.

Import doesn't trigger propagation or create DNS records. Don't import shared
production infrastructure into a disposable stack: project deletion has a wider
effect than the Pulumi resource graph.

Read more about [default variables](../../docs/default-environment-variable.md),
[domains](../../docs/custom-domain.md) and [import identities](../../docs/import-identities.md).
