# Installed-workspace code deployment

This graph is explicit: **Project → Deployment → DeployKey → CodeDeployment**.
Infrastructure creates no code implicitly, and the code receipt never creates or
claims another deployment. The example uses a new non-default development target.

## Prepare the provider host

1. Install the workspace with the pinned pnpm version and frozen lockfile, build
   the SDK/plugin, and use the local provider as documented in development setup.
2. Have stable Node >=22 and an already installed application. The included
   [`../code-workspace`](../code-workspace) app declares `convex@1.52.0` and
   TypeScript. It must be checked out on the **provider host**, not only your
   editor's filesystem. The provider never installs a global/latest CLI.
3. Configure secret `accessToken`, `teamId`, a unique `projectName`, and absolute
   `workingDirectory` (e.g. the checked-out `examples/code-workspace` path).
   `workspaceRoot` defaults to the nearest pnpm lockfile root. Declare imported
   sibling packages using workspace-relative `additionalSourcePaths`.
4. Preview and review protection/permissions before any live apply.

Protection defaults true. This example is fixture-tested, **not live-run**.
Separately review billing, ownership and credentials before executing it.

## Source and preview behavior

`sources.includes` tracks `convex/**`, including schema/component/config source.
Required manifests/config/locks and the installed CLI version are also tracked.
`convex/_generated`, caches, node_modules bytes and env files are excluded.
Check computes source/release intent; apply rejects changed reviewed snapshots.
Generated bindings and caches are written only into the isolated execution copy.

Preview validation defaults **off**. Set `dryRunOnPreview: true` to opt into
version-tested `deploy --dry-run` in genuine preview create/update callbacks.
The first infrastructure/key preview has unknown prerequisites and visibly
**skips** validation. No old key or default target is substituted. Once inputs
are known, validation can execute trusted application tooling and remote
evaluation requests, but not activate code/schema, provision infrastructure,
write deployment env values or alter AuthKit integrations.

No-change previews are not guaranteed to invoke callbacks or validate again.
An option-only or key-only real update does not push code. `lastAppliedFingerprint`
changes only after a confirmed real push; preview success is not release evidence.

## Intent, deletion and limits

Changing declared sources or stable `redeployTrigger` requests another push.
Do not use timestamps/random triggers on every evaluation. Key rotation uses the
new desired secret but never forces a source push by itself.

Deleting `CodeDeployment` forgets the release receipt; deployed code, backend,
data and credentials remain. Other graph resources still own their own deletion.
Disabling protection and destroying this entire example can delete those
separately owned infrastructure/key resources.

Reapplying older source is another deployment, **not data/schema/index rollback**.
Import/static lookup is unsupported: remote metadata cannot reconstruct source,
installed dependencies or the original fingerprint. Refresh checks target
existence, not complete remote code drift.

Failed/timeout execution may have changed the backend. Prior successful evidence
is retained, uncertainty survives refresh, and same intent is not blindly replayed.
Inspect remotely before intentionally changing the trigger/source. One code owner
per target is supported; other stacks/CI jobs need external serialization.

Only `convex@1.52.0` and its verified existing prod/dev/preview/custom paths are
eligible. Future versions/settings fail safely until compatibility is reviewed.
The source app intentionally starts with a schema-free generic query wrapper so
it compiles without checked-in generated bindings. Ordinary applications should
use their generated server wrappers.

See [generated API](../../docs/code-deployment.generated.md),
[lifecycle](../../docs/code-deployment.md), and
[workspace boundaries](../../docs/code-workspaces.md).
