# Candidate artifacts and release readiness

**Publication, tagging, agent-initiated pushes, and live mutation remain unauthorized.**
The user pushed the candidate preparation commits to the configured repository.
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
  (90.04% locally after CI portability fixes). Generated HTTP code and test-only fixtures are excluded;
  executable tooling and entrypoints remain included. TypeScript overlay runtime
  coverage is explicitly not applicable while no production overlays exist.
- Native process/redaction/descendant and complete engine tests now pass on
  Windows amd64 and Linux/Darwin amd64/arm64 in
  [the successful CI run](native-verification.md). Linux/macOS native race checks
  also pass; Windows race checks remain NOT RUN. The earlier network-disabled
  local Linux container race result remains separate evidence.
- Pinned convex 1.52.0 raw apply/dry-run fixtures cover prod/dev/existing-preview/
  custom, and real installed-pnpm staging runs the local CLI without checkout
  writes. These are offline fixtures, not a full live deployment rehearsal.
- All five CI candidate archives received native version probes and matching
  platform execution. Their downloaded bytes and checksums were independently
  compared with each artifact manifest and `SHA256SUMS`.
- Empty-PULUMI_HOME fixtures on all five native targets use the SDK's real archive URL template,
  route only that reviewed host to loopback, launch the native executable,
  verify its version and reject a deliberately wrong checksum. A separately
  packed/offline-installed SDK also auto-acquires the plugin during a real
  engine preview with Go absent from PATH. These prove SDK metadata routing and
  archive usability, **not** the availability of unpublished GitHub assets.
- The first expanded aggregate engine run timed out after 20 minutes; that
  attempt remains recorded as failed. The complete verbose rerun with the
  45-minute suite limit **passed in 2115.512 seconds (35m 15s)**, covering all
  infrastructure, credential, operation, code and public TypeScript example
  cases. The later clean-checkout CI run at `f818e7e` additionally passes the
  complete offline suite on all five native platforms, including the
  distribution-metadata changes. Neither run establishes real release-host
  asset availability or live Convex verification.
- [Scoped live verification](live-verification.md) subsequently passed project
  and default-variable cases and the separately authorized base-code lifecycle.
  The optional code/dry-run case **failed** when its
  Pro-only audit observation was denied on the free account (HTTP 403); cleanup completed and the team was
  empty afterward. Other live subsets remain NOT RUN. Restricted team creation
  remains unconditionally guarded before any request.
- The [requirement-by-requirement review](readiness-review.md) maps all 80
  requirements and 152 scenarios to evidence or explicit restrictions. Real-host
  acquisition is still a completion blocker; live coverage is partial and the
  audit-dependent code case has not passed.

The [first distribution-metadata verification run](https://github.com/l3dotdev/pulumi-convex/actions/runs/52636213771)
at commit `f35d6c1` **failed**. Windows and both macOS jobs exposed temporary-path
alias assumptions; Linux ARM64 received an x64 Pulumi CLI from the pinned setup
action. Linux amd64 passed unit, SDK, coverage, race, CLI compatibility and the
complete engine suite, then failed external offline package resolution because
the frozen workspace install had not populated registry metadata. None of these
partial results establishes a passing matrix or release readiness.

The follow-up fixes canonicalize staging paths before containment checks, install
checksum-pinned architecture-verified Pulumi binaries in explicit CI setup, and
derive an external consumer lock from reviewed registry resolutions plus the
actual packed SDK's integrity. The consumer install remains frozen and offline
with an empty metadata cache. The
[successful native rerun](native-verification.md) at `f818e7e` completed on
2026-12-30 with all five jobs passing.

The matrix in `.github/workflows/offline.yml` has read-only permissions, no live
secrets, disabled acceptance, fixed tool versions and SHA-pinned actions. CLI
dependency download is an explicit setup step, never implicit test/provider
installation. The linked run, logs and downloaded artifact checksums provide
native execution evidence; the matrix definition alone would not.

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
pnpm test:plugin:consumer
pnpm pack:candidate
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

## Configured repository and unpublished candidate

The authorized repository is
[`l3dotdev/pulumi-convex`](https://github.com/l3dotdev/pulumi-convex), default
branch `main`. `provider/internal/releaseconfig/config.json` is the reviewed
shared input for repository, candidate version, archive template, npm identity
and provenance workflow. Native schema and generated SDK metadata include:

```text
https://github.com/l3dotdev/pulumi-convex/releases/download/v${VERSION}
```

Pulumi expands the version and appends the platform-specific
`pulumi-resource-convex-v<version>-<os>-<arch>.tar.gz` filename. The SDK package
sets `pulumi.server`, and generated resource/invoke defaults carry the same URL.
There is no dependency on a public Pulumi-hosted provider with the same name.

Missing/inconsistent repository/version/provenance inputs fail before packaging.
`build:artifacts` records source commit, clean-versus-dirty local source status,
and intended workflow identity; these metadata are **not a signed attestation**.
`pack:candidate` adds only the public Node.js SDK tarball and its checksum.
The manually dispatched `.github/workflows/candidate.yml` is restricted to this
repository's `main` branch and uploads unpublished SDK/plugin artifacts. It
cannot create a tag, GitHub release, npm publication or provenance attestation.
Actual npm publishing/provenance authorization remains a later explicit step.

## Still needed before distribution

1. Confirmation of the first release version and npm publishing authority.
2. Once separately authorized and ready, actual GitHub candidate assets followed
   by clean acquisition from that host. The loopback metadata/acquisition
   fixtures already pass; real hosted acquisition is **NOT RUN**.
3. Explicitly decide the disposition of the Pro-only audit observation on a free
   account; do not weaken the check or relabel the failed attempt. The separately
   authorized base-code run adds lifecycle evidence without claiming audit
   validation. Actual live Pulumi engine/code convergence is still unverified.
   Other live subsets may remain NOT RUN, but must never be counted as passes.

An unauthenticated read of
`https://registry.npmjs.org/@l3dev%2fpulumi-convex` on
**2026-12-29 at 22:32 UTC** returned HTTP 404 (no package document). That establishes
neither npm scope ownership nor publish rights, and does not authorize a tag or
publication. The configured repository returned HTTP 200 and its `v1.0.0`
release API returned HTTP 404 at the same check. Host identity is now configured;
unpublished assets, permissions and remaining verification still block release
readiness. The npm observation is recorded in
`provider/api/evidence/npm-publication-history.json`.
