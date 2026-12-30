# Pulumi Convex v1.0.0

**Distribution status:** the npm package and native provider downloads are
published. The registry tarball matches the reviewed payload, and uncached
Windows x64 SDK/plugin acquisition and a safe engine preview passed.

Manage Convex infrastructure and deploy backend code from a TypeScript Pulumi
project.

## What's included

- A native Go provider using the Convex Management API directly, without
  `@convex-dev/platform`. Consumers don't need Go installed.
- Projects, cloud deployments, default environment variables, custom domains,
  deployment and preview keys, personal/team access tokens, and custom roles.
- All 25 supported Management API read functions, including output-form queries.
- Explicit operation receipts for actions such as recovery, invitations and
  membership changes. Deleting a receipt does not undo the remote action.
- A separate `CodeDeployment` resource that uses the application's installed,
  lockfile-controlled Convex CLI. It tracks the `"functions"` directory from
  `convex.json` by default, stages an isolated copy, and detects source changes.
- Secret-aware credentials, metadata-only imports where supported, and examples
  covering infrastructure, discovery, configuration, rotation and code deployment.

## Install

```sh
pnpm add @pulumi/pulumi @l3dev/pulumi-convex@1.0.0
```

Pulumi downloads the matching native provider from this repository's GitHub
Releases. Supported platforms are Windows x64 and Linux/macOS x64 and arm64.

See the [quick start](https://github.com/l3dotdev/pulumi-convex#quick-start)
and [examples](https://github.com/l3dotdev/pulumi-convex/tree/main/examples).

## Code deployment requirements and safety

- The provider host needs the application checkout, installed dependencies,
  Node.js 22 or newer, and the directly declared, locked `convex@1.52.0` CLI.
  The provider never installs or upgrades the application CLI.
- Code deployment targets an existing hosted deployment using a matching
  deployment-specific secret key. It does not provision a backend.
- `dryRunOnPreview` defaults to **false**. When enabled, unresolved prerequisites
  cause a visible skip; no-change previews are not guaranteed to run validation.
- Deleting `CodeDeployment` leaves deployed code and data intact. Reapplying
  older source is another deployment, not a data rollback.
- An uncertain push is not blindly replayed. Inspect the target before
  deliberately changing the source or redeploy trigger.

## Known limitations and verification scope

- Team creation is disabled pending verified official integration authentication.
- Code-resource import is unsupported; refresh does not prove remote source
  matches the local checkout.
- Audit logs require Convex Pro. The audit-dependent live code/dry-run test failed
  with HTTP 403 on the free test account. Separate live project, default-variable
  and base-code lifecycle tests passed, with run-owned resources cleaned up.
- Offline Pulumi-engine and pinned-CLI tests are distinct from live acceptance.
  Actual live Pulumi-engine/code convergence remains unverified.
- Windows race checks were not run. Artifact metadata is not a signed provenance
  attestation.

See [live verification](https://github.com/l3dotdev/pulumi-convex/blob/main/docs/live-verification.md)
and [release verification](https://github.com/l3dotdev/pulumi-convex/blob/main/docs/release.md)
for the recorded scope and distribution gates.
