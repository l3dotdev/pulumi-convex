# Pulumi Convex v1.1.0

Improve large-stack Management API scheduling and recovery for default
environment variables.

## What's changed

- Per-provider request concurrency and pacing cover resources, invokes,
  reconciliation reads, and safe-read retries. HTTP 429 responses establish a
  shared cooldown without automatically replaying mutations.
- Default-variable writes are serialized per project. Compatible default-only
  creates and updates can share bounded batches while retaining independent
  resource identities and recovery outcomes. Deletes and propagation remain
  individual requests.
- Ambiguous default-only upserts use bounded exact-tuple reads to confirm
  convergence, without replaying the write. Unconfirmed outcomes retain identity
  and secret pending intent in the checkpoint.
- Uncertain propagation submissions remain explicit across refresh and reapply.
  A matching default value does not prove rollout submission; unchanged reapply
  will not silently submit another rollout.

## Configuration and recovery

New optional provider settings default to:

| Setting                    | Default | Range                     |
| -------------------------- | ------- | ------------------------- |
| `maxConcurrentRequests`    | 5       | 1–64                      |
| `requestsPerSecond`        | 5       | 0.1–100                   |
| `defaultVariableBatchSize` | 20      | 1–50; 1 disables batching |

These are provider-side controls, not documented Convex quotas. Existing tuple
identities and value secrecy are preserved. For unresolved propagation, inspect
remote state and follow the explicit policy-disable acknowledgement procedure
before deliberately requesting another rollout. Earlier submitted work may
still execute.

See [configuration](https://github.com/l3dotdev/pulumi-convex/blob/v1.1.0/docs/configuration.md)
and [default-variable recovery](https://github.com/l3dotdev/pulumi-convex/blob/v1.1.0/docs/default-environment-variable.md).

## Install

```sh
pnpm add @pulumi/pulumi @l3dev/pulumi-convex@1.1.0
```

[@l3dev/pulumi-convex@1.1.0](https://www.npmjs.com/package/@l3dev/pulumi-convex/v/1.1.0)
is published on npm, with `latest` pointing to `1.1.0`. Its tarball matches the
reviewed SDK attached to this release.

This release contains native provider archives for Windows x64
and Linux/macOS x64 and arm64, checksums, a source-attributed manifest, the MIT
license, and the matching SDK tarball.

Pulumi uses the installed SDK's metadata to acquire the matching native provider
from this GitHub release. Consumers do not need Go installed.

## Verification scope and limitations

[GitHub offline verification](https://github.com/l3dotdev/pulumi-convex/actions/runs/53146652590)
passed on all five native platforms for source
`2ee242e84cf91b26764f194b51251e40ddcaa409`. Linux/macOS native race checks passed;
the Windows CI race step was skipped. Fixture-backed engine coverage includes
100-resource convergence, refresh and unchanged reapply, partial batch outcomes,
and restart-safe propagation recovery. See the
[bulk verification map](https://github.com/l3dotdev/pulumi-convex/blob/v1.1.0/docs/bulk-verification.md).

These tests are not new live Convex verification. No batch atomicity,
exactly-once rollout execution, or cross-process coordination is claimed.
Restricted team creation remains disabled, and the earlier live acceptance
limitations still apply. Artifact metadata is not a signed provenance attestation.
