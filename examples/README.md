# Examples

Start with [project-deployment](project-deployment/README.md) to create a backend,
or [discovery](discovery/README.md) to read existing infrastructure without
changing it.

Each example is a small TypeScript program using `@l3dev/pulumi-convex`.

## Choose an example

| Example                                                      | What it shows                                                                 |
| ------------------------------------------------------------ | ----------------------------------------------------------------------------- |
| [Project and deployment](project-deployment/README.md)       | Create a protected project and production backend                             |
| [Configuration](configuration/README.md)                     | Set secret defaults, optionally attach a domain, or import existing resources |
| [Code deployment](code-deployment/README.md)                 | Deploy backend code from an installed application workspace                   |
| [Credential rotation](credential-rotation/README.md)         | Create and rotate credentials without managing your bootstrap token           |
| [Custom roles](custom-roles/README.md)                       | Define permissions without assigning them to members                          |
| [Discovery](discovery/README.md)                             | Look up projects, deployments and available regions                           |
| [Configuration discovery](configuration-discovery/README.md) | Read credential metadata, defaults, roles and team information                |
| [Operations](operations/README.md)                           | Request a specific recovery, invitation or other action                       |

[`code-workspace/`](code-workspace/) is the tiny backend used by the code example.
It is an application, not a Pulumi stack.

## Running an example

These examples use the SDK and provider from this checkout so you can run the
code you're reviewing. You'll need Node.js, pnpm, Go and the Pulumi CLI; see
[contributor prerequisites](../docs/development.md#prerequisites) for versions.

From the repository root:

```sh
pnpm install --frozen-lockfile
pnpm deps:go
pnpm build
pulumi plugin install resource convex 1.0.0 --file provider/bin --exact --reinstall
```

The SDK is linked through the pnpm workspace. The last command installs the
locally built native provider. Applications using the npm package download the
matching provider automatically and do not need Go.

Then open an example directory and create a stack:

```sh
cd examples/project-deployment
pulumi stack init dev
pulumi config set teamId YOUR_TEAM_ID
pulumi config set --secret accessToken
pulumi preview
```

Use a Pulumi backend you control. A local backend works too; a Pulumi Cloud
account is not required. Each example README lists any additional configuration.
These examples use their own `teamId` and `accessToken` settings with an explicit
provider, rather than the default provider's `convex:` settings.

Only run `pulumi up` after reviewing the preview, permissions and possible cost.

## Before you apply or destroy

- Use a disposable team/account when experimenting with credential creation.
- Most examples enable `protect: true`. Removing protection is a deliberate
  choice, not a prerequisite for preview.
- Deleting a project also deletes its remote deployments, even if another stack
  manages them. Don't import shared production resources into a test stack.
- Read-only examples still make authenticated API requests during preview.
- Plan-specific features may be unavailable. In particular,
  `configuration-discovery` includes Pro-only audit queries.

Ordinary repository tests compile and run these programs against fixtures; they
don't apply examples to your account. See the separately recorded
[live test results](../docs/live-verification.md) for what has actually been tested.
