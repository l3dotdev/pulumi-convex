# Release runbook

The planned first release is **v1.0.0**, with the TypeScript package
**@l3dev/pulumi-convex@1.0.0** and native plugins hosted on GitHub Releases.
The user has authorized release work, but publication is gated on the checks
below. Preparation and dry-runs do not mean anything has been published.
No additional live Convex mutation or paid-plan upgrade is authorized by this
runbook.

## Final candidate

The latest implementation candidate is
`256245e5234c15f5f1acd7f1434a33d1f43d0170`, including the publication-ready
READMEs and `convex.json` functions-directory fix.
[Offline verification 52761501930](https://github.com/l3dotdev/pulumi-convex/actions/runs/52761501930)
was running when this release preparation began. Require a completed successful
five-platform result; the earlier passing run does not verify this revision.

Local preparation on 2026-12-30:

- Built all five native archives from that clean commit and packed the SDK into
  ignored `dist/candidate-v1.0.0/`. Byte counts and SHA-256 checksums match
  `artifacts.json` and `SHA256SUMS`.
- The local Windows binary's version probe passed. Other local outputs were
  cross-compiled, not natively executed; obtain their native evidence from CI.
- Empty-plugin-home explicit acquisition, wrong-checksum rejection, and packed-SDK
  automatic acquisition/engine preview passed on Windows without Go in the child
  PATH. These still use loopback download fixtures, not GitHub-hosted assets.
- `npm publish <packed-sdk> --dry-run --access public` passed for the exact
  candidate tarball. This validates packaging, not a real publication or 2FA.
- npm authentication returned `l3dotdev`; `npm org ls l3dev --json` reports that
  account as an owner. GitHub reports repository administration/push permissions.
- A fresh registry lookup returned HTTP 404 for the package. No GitHub release
  exists yet. Recheck immediately before publication to avoid version collisions.

**License packaging follow-up:** the user confirmed adding the declared MIT
license with `Copyright (c) 2026 l3dotdev`. The root `LICENSE` is canonical;
SDK generation copies it into `sdk/nodejs/LICENSE`. Generation checks reject a
missing or stale copy, and package checks require the exact canonical text in the
tarball. Rebuild/repack the final clean revision: the earlier 219-file tarball
predates this fix and must not be published.

Any subsequent change to the selected release revision requires rebuilding and
repacking from that clean revision and obtaining matching verification. Never
tag a later commit while publishing artifacts whose manifest names an older one.
The [prepared release notes](release-notes-v1.0.0.md) describe the intended release
without claiming pending verification has passed.

## Current evidence

- Pinned API/client/schema/SDK and API documentation compare deterministically.
- All 54 management operations have registered public mappings, explicit
  implementation/restriction status and referenced offline tests. See the
  [generated support matrix](support.generated.md).
- The SDK passes strict consumer compilation, five Vitest behavior cases and an
  external offline pnpm tarball install with runtime/declaration/plugin-metadata
  checks. It installs neither an application CLI nor a Go toolchain.
- Handwritten Go aggregate statement coverage passes the unchanged **90%** gate
  (90.07% locally after the functions-directory fix). Generated HTTP code and test-only fixtures are excluded;
  executable tooling and entrypoints remain included. TypeScript overlay runtime
  coverage is explicitly not applicable while no production overlays exist.
- Native process/redaction/descendant and complete engine tests passed at
  `f818e7e` on Windows amd64 and Linux/Darwin amd64/arm64 in
  [the earlier successful CI run](native-verification.md). Linux/macOS native race checks
  also pass; Windows race checks remain NOT RUN. The earlier network-disabled
  local Linux container race result remains separate evidence.
- Pinned convex 1.52.0 raw apply/dry-run fixtures cover prod/dev/existing-preview/
  custom, and real installed-pnpm staging runs the local CLI without checkout
  writes. These are offline fixtures, not a full live deployment rehearsal.
- All five earlier CI candidate archives received native version probes and matching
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
  requirements and the original 152 scenarios, with an addendum for the four
  functions-directory scenarios (156 total), to evidence or explicit restrictions. Real-host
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

## Distribution identity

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
Its metadata must not be described as npm provenance or a signed attestation.
The initial manual publication does not promise either.

## Publication order

1. Select the final clean source revision, including the license packaging fix.
   Require successful five-platform verification for that revision,
   then build/collect the matching archives and SDK tarball. Review manifests,
   byte counts, checksums, native probes and packed contents; preserve evidence.
2. Recheck npm identity/scope rights, registry version availability, GitHub
   permissions and absence of an existing `v1.0.0` tag/release. Keep any npm
   2FA prompt interactive; never save a one-time code or token in source.
3. Create the GitHub `v1.0.0` tag/release targeting the selected commit and upload
   the five platform archives plus `SHA256SUMS` and the canonical `LICENSE`.
   Use the reviewed
   [release notes](release-notes-v1.0.0.md). Do not upload live credentials,
   acceptance directories or whole CI evidence bundles.
4. Download the actual hosted archives and compare them against the reviewed
   checksums. With an empty `PULUMI_HOME`, no ambient plugin, no Go in the child
   PATH and **no download-URL overrides**, verify the real host using the
   packed SDK's plugin metadata and a safe engine preview. Keep the backend
   local and avoid any live Convex mutation. Platform-specific execution claims
   require native runs; downloading all archives on Windows does not execute
   the Linux/macOS binaries. Record actual results before completing task 13.4.
5. Only after real-host acquisition succeeds, publish the **reviewed tarball**,
   not a freshly repacked working directory:

   ```sh
   npm publish dist/candidate-v1.0.0/l3dev-pulumi-convex-1.0.0.tgz --access public --registry=https://registry.npmjs.org
   ```

6. Check registry name/version/dist-tag/integrity and installation of the actual
   registry package in a fresh consumer. Verify native acquisition and a safe
   preview again, retain results, and then update release status/evidence.

If a stage fails, stop there. In particular, a failed GitHub acquisition must not
be followed by npm publication. Do not overwrite already published bytes or
blindly retry an ambiguous publish; inspect GitHub/npm state first.

## Verification limits to retain

- The Pro-only audit-dependent code/dry-run attempt remains failed with HTTP 403.
  The separately authorized base-code lifecycle passed; it does not establish
  the missing audit observations.
- Actual **live** Pulumi-engine/code convergence remains unverified. The passing
  engine suites use controlled offline backends/runners.
- Restricted team creation remains unconditionally disabled. Other live subsets
  may remain NOT RUN and must not be counted as passes.
- Windows race checks remain NOT RUN. Candidate metadata is not a signed
  attestation. The earlier failed runs remain recorded as failures.

## Historical availability check

An unauthenticated read of
`https://registry.npmjs.org/@l3dev%2fpulumi-convex` on
**2026-12-29 at 22:32 UTC** returned HTTP 404 (no package document). That establishes
neither npm scope ownership nor publish rights. The configured repository
returned HTTP 200 and its `v1.0.0` release API returned HTTP 404 at the same
check. The earlier observation is preserved in
`provider/api/evidence/npm-publication-history.json`.
