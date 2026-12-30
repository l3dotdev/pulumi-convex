# @l3dev/pulumi-convex

Manage Convex projects, backends, configuration and credentials with Pulumi and
TypeScript. Add `CodeDeployment` when you also want Pulumi to push your
application's backend code.

The SDK uses a native Go provider, but consumers don't need Go installed.
Supported provider platforms are Windows x64 and Linux/macOS x64 and arm64.

## Install

Add the SDK to a Pulumi TypeScript project:

```sh
pnpm add @pulumi/pulumi @l3dev/pulumi-convex
```

Pulumi downloads the matching native provider automatically. The SDK does not
install the Convex CLI.

## Create a backend

Configure a Convex management token and team:

```sh
pulumi config set convex:teamId YOUR_TEAM_ID
pulumi config set --secret convex:accessToken
```

The secret command prompts for the token; don't put it in source control.

```ts
import * as convex from "@l3dev/pulumi-convex";

const project = new convex.Project(
  "app",
  { name: "My Convex app" },
  { protect: true },
);

const backend = new convex.Deployment(
  "backend",
  {
    projectId: project.id,
    deploymentType: convex.DeploymentType.Production,
    isDefault: true,
  },
  { protect: true },
);

export const deploymentUrl = backend.deploymentUrl;
```

Run `pulumi preview` to review the changes, then `pulumi up` when ready. Applying
creates real resources and may incur charges. Deleting a Convex project deletes
its deployments too, including ones outside the current stack.

## Deploy application code

`CodeDeployment` takes an existing deployment, its secret deployment-specific
key and the path to an installed application workspace.

The provider host needs the checkout, installed dependencies, **Convex CLI
1.52.0** and **Node.js 22 or newer**. Nothing installs or upgrades application
dependencies implicitly. Infrastructure-only stacks do not need the Convex CLI.

`dryRunOnPreview` defaults to false. When enabled, known-input planned
creates/updates can run CLI dry-run validation. Unknown prerequisites visibly
skip; no-change previews aren't guaranteed to validate again. Validation executes
trusted application tooling and may make remote evaluation requests—it is not
a sandbox or a complete deployment rehearsal.

See the
[code-deployment example](https://github.com/l3dotdev/pulumi-convex/tree/main/examples/code-deployment)
for the project → deployment → key → code workflow.

## Important boundaries

- Deleting a code resource removes its release record, not deployed code or data.
  Reapplying older source is another deployment, not automatic rollback.
- Operation resources require a deliberate `executionKey`. Deleting their
  records does not undo recovery, invitations, permission changes or other actions.
  Code/operation records do not support import or static lookup.
- Managed keys require a supported non-OAuth credential context. The
  `credentialContext` setting is a label such as `personalAccessToken` or
  `teamAccessToken`, not another secret. Declare the actual credential type.
- Prefer Output queries for sensitive results. Ordinary Promise results carrying
  values, emails or audit metadata need explicit `pulumi.secret(...)` wrapping.
- Convex permissions and plan limits still apply. Audit logs require Pro;
  restricted team creation remains disabled. Short-lived tokens are not renewed
  automatically.

## Learn more

- [Examples](https://github.com/l3dotdev/pulumi-convex/tree/main/examples)
- [Configuration and imports](https://github.com/l3dotdev/pulumi-convex/blob/main/docs/import-identities.md)
- [Credential ownership](https://github.com/l3dotdev/pulumi-convex/blob/main/docs/credential-ownership.md)
- [Supported operations](https://github.com/l3dotdev/pulumi-convex/blob/main/docs/support.generated.md)
- [Scoped live results](https://github.com/l3dotdev/pulumi-convex/blob/main/docs/live-verification.md)
- [Running examples from source](https://github.com/l3dotdev/pulumi-convex/tree/main/examples#running-an-example)
