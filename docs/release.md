# Candidate artifacts and release readiness

**Nothing is authorized for publication, tagging, pushing, or live mutation.**
`1.0.0` remains candidate/scaffold metadata, not a claim of an existing release.

## Current evidence

- Pinned API/client/schema/SDK and API documentation compare deterministically.
- All 54 management operations have registered public mappings, explicit
  implementation/restriction status and referenced offline tests. See the
  [generated support matrix](support.generated.md).
- The SDK passes strict consumer compilation, five Vitest behavior cases and an
  external offline pnpm tarball install with runtime/declaration/plugin-metadata
  checks. It installs neither an application CLI nor a Go toolchain.
- Handwritten Go aggregate statement coverage passes the unchanged **90%** gate
  (90.02% locally). Generated HTTP code and test-only fixtures are excluded;
  executable tooling and entrypoints remain included. TypeScript overlay runtime
  coverage is explicitly not applicable while no production overlays exist.
- Native Windows process/redaction/descendant tests pass. A network-disabled,
  read-only-source Linux Go 1.27.5 container passes race tests for management,
  code, resource, operation and configuration packages, including Unix process
  groups. This is not a macOS or ARM runtime result.
- Pinned convex 1.52.0 raw apply/dry-run fixtures cover prod/dev/existing-preview/
  custom, and real installed-pnpm staging runs the local CLI without checkout
  writes. These are offline fixtures, not a full live deployment rehearsal.
- Five native candidate archives and checksums were built. Only Windows amd64
  received a local native version probe; Linux/Darwin amd64/arm64 are
  **cross-compiled, native execution not run**.
- An empty-PULUMI_HOME Windows fixture downloaded the candidate archive from
  loopback, launched its native executable, verified version metadata and
  rejected a deliberately wrong checksum. This is explicit fixture acquisition,
  **not** the packed SDK's configured real-host download metadata (still absent).
- The first expanded aggregate engine run timed out after 20 minutes; that
  attempt remains recorded as failed. The complete verbose rerun with the
  45-minute suite limit **passed in 2115.512 seconds (35m 15s)**, covering all
  infrastructure, credential, operation, code and public TypeScript example
  cases. This local fixture pass does not establish clean-checkout or remaining
  native-platform/release-host readiness.
- Every live acceptance subset is **NOT RUN**. Restricted team creation remains
  unconditionally guarded before any request.

The GitHub Actions native-platform matrix is prepared in
`.github/workflows/offline.yml`, but has not run remotely. Its pull-request jobs
have read-only permissions, no live secrets, disabled acceptance, fixed tool
versions, and SHA-pinned actions. A matrix definition is not evidence that those
native jobs have passed.

## Local candidate commands

```sh
pnpm install --frozen-lockfile
pnpm deps:go
pnpm generate:check
pnpm contract:check
pnpm lint
pnpm format:check
pnpm typecheck
pnpm test
pnpm test:sdk
pnpm test:coverage
pnpm test:cli
pnpm test:engine
pnpm pack:check
pnpm build:artifacts
pnpm test:plugin:fixture
```

`pnpm test:race` additionally requires cgo and a supported C compiler; Windows
without that compiler must not silently count its skip as a pass. Linux CI runs
it with cgo enabled. The local container race run uses the official
`golang:1.27.5-bookworm` amd64 manifest
`sha256:d0734662b38262ef9459e5e277c06ecc8764b0e0fe423832aad928f1be565a65`,
no network, and read-only repository/module-cache mounts.

`build:artifacts` never publishes. It builds Windows amd64 and Linux/Darwin
amd64/arm64 with version-aligned, trimpath native Go executables; validates
GOOS/GOARCH metadata; probes only the host-compatible executable; and writes
deterministic root-executable tar.gz archives, `SHA256SUMS`, and `artifacts.json`
under ignored `dist/candidate-v1.0.0/`. `CONVEX_BUILD_TARGETS` may select a validated
comma-separated subset. Cross compilation is not a substitute for native
management/CLI/process execution in the matrix.

## Inputs still needed before distribution

1. The authorized source repository and actual provider archive download host,
   including the intended release URL format and provenance identity.
2. Confirmation of the first release version and npm publishing authority.
3. Clean uncached plugin acquisition from the candidate fixtures and, once
   supplied, the configured candidate host using the packed SDK's real metadata.
4. Complete passing offline/native-platform readiness evidence. Separately
   authorized live subsets may remain NOT RUN, but may never be called passes.

An unauthenticated read of
`https://registry.npmjs.org/@l3dev%2fpulumi-convex` on
**2026-12-29 at 21:53 UTC** returned HTTP 404 (no package document). That establishes
neither npm scope ownership nor publish rights, and does not authorize a tag or
publication. There is still no configured Git remote/release host. Do not invent
a GitHub owner/repository, provenance setting or plugin download URL from the
package name. Missing distribution inputs block release readiness.
