# Code-deployment workspace prerequisites

`CodeDeployment` uses these helpers for declared source tracking and isolated
execution. See [lifecycle and limits](code-deployment.md) for the exact verified
version/target boundary and why raw CLI dry-run is not safe by itself.

## Local CLI resolution

The provider host must already have the application checkout, its installed
dependencies, and stable Node.js >=22. The application's own `package.json`
must directly declare `convex` in dependencies or devDependencies.

`workingDirectory` selects that application. `workspaceRoot`, when omitted,
is the nearest ancestor containing `pnpm-lock.yaml`. An explicit root must
contain the application after real-path resolution. The initial implementation
supports the pnpm v9-format lockfile used by pnpm 10.

The application importer, dependency specifier and installed version must match
the lockfile. The provider searches application/ancestor `node_modules` inside
the declared workspace, follows pnpm links, and reads `convex/package.json`.
Its declared `bin.convex` (or string bin) must be an existing `.js` file inside
the resolved package. Windows junctions are resolved through filesystem handles,
not `filepath.EvalSymlinks` alone.

The inspected compatibility candidate is **convex 1.52.0**, declaring Node
`>=22.0.0`. Other versions are rejected without installation or upgrade.
`node --version` uses an argument-array runner; package resolution itself never
launches the CLI, invokes a package manager or contacts Convex. There is no npx,
pnpm dlx, global CLI, shell command, or saved-login fallback. Management-only
resources do not invoke these helpers and need no Node/application installation.

Version-specific integration suppression and target compatibility are verified
with pinned offline fixtures; this is not comprehensive live evidence.

`pnpm test:cli` exercises the **installed pinned bundle's** existing-deployment
preflight for prod/dev/existing-preview/custom, in apply and dry-run modes.
Only main dispatch and integration/push boundaries are adapted in memory;
the actual suppression branch and config parsing are unchanged. A positive
control proves raw dry-run without suppression reaches the forbidden AuthKit
preflight. Suppression reaches the controlled push boundary without integration
calls; index/backfill/staged-schema confirmations remain enabled.
The separate unmodified-CLI fixture exercises full apply/dry-run request paths,
bundling, codegen and typechecking on all four existing target types. A copied
real pnpm workspace also runs the pinned CLI version command without checkout
writes. Neither is live acceptance or a complete deployment rehearsal.

Command construction supplies version-gated `--skip-workos-check` and the
private env file. There is no `--yes`, arbitrary hook, URL/admin-key argument,
preview provisioning or blanket index-check bypass. Narrow deletion/unstaging
acknowledgments map only to their specific flags.

## Declared sources and fingerprints

When `sources.includes` is omitted or empty, the provider reads `"functions"`
from the application's `convex.json` and tracks that directory recursively.
For example, `{"functions":"src/backend/"}` tracks `src/backend/**` automatically,
including its functions, schema and component configuration. The path is literal,
relative to the application, and may start with `./` or end with `/`; it cannot
escape the application or select an excluded path. Ancestor `convex.json` files
do not select the application's functions directory.

The default is `convex/` when `"functions"` is absent. With no `convex.json`, the
provider matches the pinned CLI's defaults: `src/convex/` for applications
declaring `react-scripts` in dependencies or devDependencies, otherwise `convex/`.
Malformed config or a non-string/empty `"functions"` fails source capture without
echoing config contents.

Nonempty `sources.includes` **replaces** the automatic directory selection.
Includes and excludes are application-relative slash-separated globs supporting
`*`, `**`, `?` (not braces or character classes). Excludes apply to automatic
sources too. Literal `additionalPaths` are workspace-relative files or
directories: declare imported monorepo packages there. External paths/traversal
are rejected. Additional roots are tracked recursively; application-relative
excludes do not silently exclude sibling packages.

The source fingerprint includes sorted workspace-relative slash paths, exact
bytes and link routing, plus the resolved CLI version. Required manifests,
`pnpm-lock.yaml`, `pnpm-workspace.yaml`, `convex.json`, and applicable ancestor
`tsconfig*.json` are always tracked. Declare any other config or inherited
TypeScript configuration outside those paths explicitly.

`.git`, `node_modules` bytes, `_generated`, `.cache`, `.convex`, `coverage`,
`dist`, `.env`, and `.env.*` are always excluded. An innocuous-looking source
link to an excluded path is rejected. Declared links must resolve inside the
workspace and declared source roots; cycles are rejected. Dependency package
metadata/version and manifests/locks are tracked rather than every installed
dependency byte.

The effective release fingerprint additionally tracks target name, verified
typecheck/codegen settings, audit message, narrow destructive acknowledgments
and explicit redeploy trigger.
Credentials, secret application environment, and preview-only policy are not
fields of the public hashing structure. Secret configuration requires separate
secret lifecycle accounting when the resource is registered; never expose its
digest as public metadata.

Snapshots are bounded at 128 MiB. Contents are transient staging data, not state
or logs. Excluded/generated writes must not produce an endless redeploy loop.
Do not put secrets in tracked source/config files: contents necessarily affect
the public source digest. Undeclared imports, arbitrary runtime-loaded files and
manually edited untracked installed dependencies are outside drift guarantees.

## Isolated staging and credentials

Before allocating an execution directory, staging rechecks the expected release
fingerprint from the reviewed plan. It copies source bytes and installed
dependencies into a private workspace, preserving relative application/package
layout. Directory links and pnpm junctions are remapped to the execution copy,
never back to caller-owned package sources. Dependency bytes are copied, not
shared hardlinks: even a write into staged node_modules cannot modify the caller.

Imported workspace packages require declared source roots/manifests. Unrelated
workspace-project links in pnpm's shared hoist directory are omitted rather
than pointing back to the checkout. Direct/package-local undeclared dependencies
still fail closed. Absolute caller paths in copied pnpm bin-shim NODE_PATH entries
are remapped into the staging root. Installed
stores outside the declared workspace and host-unsupported file-symlink layouts
fail clearly rather than running in the checkout. Staging trades copying cost
for isolation; it does not install packages. Generated/cache files and temporary
credential files belong to the copy. The caller fingerprint is checked again
after copying to reject source changes during staging.

Private directories use owner-only Unix permissions or a protected Windows
owner/SYSTEM DACL. A stage-owned `--env-file` credential is removed on callback
success, failure or cancellation. Closing staging removes only its own temporary
root, without traversing links into caller data. Forced host termination can
still leave private temporary files; this is not a security sandbox for malicious
application code.

## Explicit target and environment boundary

Code-target helpers accept only a desired `dev|prod|preview|custom:name|secret`
deployment-specific key matching the requested name. Project-wide keys,
`preview:team:project` provisioning keys, opaque legacy keys, invalid names and
mismatches fail before any request. Parsing checks routing, not remote
authorization; it never reads old state or an ambient key.

Supported Management API GET verifies the same hosted cloud name and deployment
type, exact project ID and authoritative regional HTTPS URL. Local/self-hosted
targets are rejected. This performs no push/provisioning. Candidate metadata
support for a deployment type does not advertise real CLI push compatibility;
that still requires version-specific controlled CLI tests.

Child environments are rebuilt from documented runtime essentials only:
PATH (with the chosen Node directory first), Windows system variables,
LANG/LC_ALL/TZ, and provider-controlled HOME/USERPROFILE, XDG/AppData directories,
temporary directories and noninteractive/color/privacy flags. Ambient Convex
variables, provider tokens, Node preload/module flags, proxies, arbitrary app
secrets, saved login locations and CI/OIDC minting tokens are not inherited.
Authentication is supplied through the separate private env file, never
`--admin-key` arguments. Caller-supplied application environment maps are not
supported by these helpers.

## Verification

Offline fixtures cover local/hoisted/pnpm-linked layouts, paths with spaces,
strict lock matching, missing/unsupported installations, runtime probes, exact
source/config/lock/settings changes, monorepo roots, generated/secret exclusions,
custom functions directories, config-selected staging and replan checks,
platform-neutral ordering, source-link routing and cycles. Windows junction
cases run without requiring privileged symlink creation.
