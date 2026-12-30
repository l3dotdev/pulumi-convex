# Pulumi Convex

Manage Convex infrastructure and deploy your backend code with Pulumi and
TypeScript.

Define projects, deployments, configuration and credentials alongside the rest
of your infrastructure. When you want Pulumi to deploy application code too,
add a separate `CodeDeployment` resource that uses your application's installed
Convex CLI.

## What you can manage

| Use case                     | Resources and functions                                                |
| ---------------------------- | ---------------------------------------------------------------------- |
| Set up a backend             | Projects and cloud deployments                                         |
| Configure an application     | Default environment variables and custom domains                       |
| Manage access                | Deploy keys, preview keys, access tokens and custom roles              |
| Read existing infrastructure | Project, deployment, configuration and team queries                    |
| Run a deliberate action      | Recovery, invitations, role changes and other operation resources      |
| Deploy code                  | `CodeDeployment`, with source tracking and optional preview validation |

Infrastructure and code deployment are independent: creating a backend does not
push application code.

## Quick start

You'll need a Pulumi TypeScript project and a Convex management token with access
to the team you want to manage.

### 1. Install the SDK

```sh
pnpm add @pulumi/pulumi @l3dev/pulumi-convex
```

Pulumi downloads the matching native provider automatically; consumers do not
need Go. To run the repository examples from source, follow the
[local example setup](examples/README.md#running-an-example).

### 2. Configure your team and token

```sh
pulumi config set convex:teamId YOUR_TEAM_ID
pulumi config set --secret convex:accessToken
```

The second command prompts for the token so it doesn't need to appear in your
shell history. Keep tokens out of source control.

### 3. Describe your backend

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

### 4. Review before applying

```sh
pulumi preview
pulumi up
```

Applying creates real Convex resources and may incur charges. The example uses
Pulumi protection to help prevent accidental deletion.

## Deploying application code

Use `CodeDeployment` after a deployment and its deployment-specific key exist.
The [code-deployment example](examples/code-deployment/README.md) shows the full
project → backend → key → code workflow.

The machine running the provider needs your checked-out application, installed
dependencies, **Convex CLI 1.52.0** and **Node.js 22 or newer**. The provider uses
that installed CLI; it doesn't install or upgrade application dependencies.

Preview validation is off by default. Setting `dryRunOnPreview: true` enables
CLI dry-run validation when the required inputs are known. It can execute
application tooling and make remote evaluation requests, so use trusted code.
Unknown inputs produce a visible skip, not a successful validation.

## A few things to know

- **Deleting a project is destructive.** Convex deletes its deployments too,
  including deployments not managed by the current stack.
- **Deleting a code resource doesn't remove deployed code.** It removes Pulumi's
  release record. Reapplying older source is another deployment, not data rollback.
- **Operation resources aren't undo buttons.** An `executionKey` records your
  intent to run an action. Deleting its record doesn't reverse the action.
- **Credential types matter.** Managed keys require an explicitly supported
  non-OAuth credential context. `credentialContext` is a type label, not a
  second token. See [credential ownership](docs/credential-ownership.md).
- **Prefer Output queries for sensitive data.** Ordinary Promise queries need
  explicit `pulumi.secret(...)` wrapping when their results contain secrets.
- **Convex plan limits still apply.** For example, audit-log access requires Pro.
  Restricted team creation is disabled.

## Examples and documentation

- [Choose an example](examples/README.md)
- [Project lifecycle](docs/project.md) and [deployment settings](docs/deployment.md)
- [Configuration](docs/configuration.md) and [importing resources](docs/import-identities.md)
- [Code deployment](docs/code-deployment.md) and [workspace requirements](docs/code-workspaces.md)
- [Supported operations and limits](docs/support.generated.md)

The native provider supports Windows x64 and Linux/macOS x64 and arm64.
See [test coverage](docs/testing.md) and [scoped live results](docs/live-verification.md)
for the tested workflows and known verification limits.

## Contributing

Start with [contributor setup](docs/development.md) and
[quality checks](docs/quality.md). Ordinary tests use local fixtures and don't
need Convex credentials.

| Directory     | Contents                                    |
| ------------- | ------------------------------------------- |
| `provider/`   | Native Go provider, schema and tests        |
| `sdk/nodejs/` | Generated TypeScript SDK and consumer tests |
| `examples/`   | Runnable TypeScript programs                |
| `docs/`       | Usage, development and verification guides  |
| `scripts/`    | Workspace tooling                           |
