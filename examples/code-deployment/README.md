# Deploy backend code

This example creates a project, a development backend and a deployment-specific
key, then deploys the application in [`code-workspace/`](../code-workspace/).

The dependency chain is explicit:

```text
Project → Deployment → DeployKey → CodeDeployment
```

Creating infrastructure alone doesn't push code. `CodeDeployment` owns the
release record, not the backend or its data.

## Prepare the machine running Pulumi

Complete the [shared setup](../README.md#running-an-example). Code deployment also
requires **Node.js 22 or newer**, the application's installed **Convex CLI
1.52.0**, and access to its files on the machine running the provider.

The root frozen pnpm install prepares the included application. The provider
doesn't run a package install, fetch a latest CLI or use a global Convex binary.
Remote runners need their own checkout and installed dependencies.

From this directory:

```sh
pulumi stack init dev
pulumi config set teamId YOUR_TEAM_ID
pulumi config set --secret accessToken
pulumi config set projectName my-code-example
pulumi config set workingDirectory /absolute/path/to/examples/code-workspace
pulumi preview
```

Use an independent PAT for management authentication. The code resource uses the
deployment-specific key created by the program, not the PAT.

Resources are protected by default. Review permissions, ownership and cost before
applying; deliberately removing protection later can allow backend/data deletion.

## What causes a deployment?

- Changing tracked source files or deployment-affecting settings.
- Changing `redeployTrigger` to a new stable label.

An unchanged apply doesn't push again. Rotating only the key or changing
preview-validation policy doesn't create a new code release.

By default, source tracking follows `"functions"` in the application's
`convex.json`, falling back to `convex/`. For example,
`{"functions":"src/backend/"}` tracks that directory without an explicit include.
Without a config file, apps using `react-scripts` default to `src/convex/`.
Setting `sources.includes` explicitly replaces this automatic selection.

Required configuration, manifests and locks are always tracked. Generated files,
caches, env files and dependency bytes don't enter the public source fingerprint.
For monorepos, use `workspaceRoot` and workspace-relative `additionalSourcePaths`
to declare imported sibling packages.

Generation runs in an isolated copy. If source changes after planning, apply
fails and asks you to replan rather than deploying a different snapshot.

## Optional preview validation

Preview validation is **off by default**. Enable it with:

```sh
pulumi config set dryRunOnPreview true
```

When a planned create/update has known prerequisites, the provider runs the
installed CLI's guarded `deploy --dry-run` path. During the first preview the
new backend/key are unknown, so validation visibly **skips**. A no-change
preview isn't guaranteed to run validation again.

Dry-run can execute trusted application tooling and make remote evaluation
requests. It isn't an offline sandbox or a complete deployment rehearsal.
Successful validation doesn't update the last successful release fingerprint.

## Deletion, failures and rollback

Deleting only `CodeDeployment` leaves deployed code and data intact. Destroying
the entire stack can still delete the separately managed key and backend.

Reapplying older source is another deployment—not a rollback of data, indexes
or schema transitions. Code-resource import is unsupported, and refresh checks
target existence rather than proving that remote source matches local files.

A failed or timed-out push may have changed the backend. The provider retains
earlier successful release evidence and doesn't blindly replay the same attempt.
Inspect Convex before changing source or the trigger to try again. Use one code
owner per backend and coordinate other stacks/CI jobs externally.

This exact development-target example has offline engine coverage. Separate
production-target live tests passed the base code lifecycle; the audit-dependent
preview test failed on a free account because audit logs require Pro. See
[live results](../../docs/live-verification.md),
[code lifecycle](../../docs/code-deployment.md) and
[workspace requirements](../../docs/code-workspaces.md).
