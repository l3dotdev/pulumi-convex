# Release runbook

## Published v1.1.0 (GitHub and npm)

[GitHub v1.1.0](https://github.com/l3dotdev/pulumi-convex/releases/tag/v1.1.0)
is published from `2ee242e84cf91b26764f194b51251e40ddcaa409`, after
[Offline verification 53146652590](https://github.com/l3dotdev/pulumi-convex/actions/runs/53146652590)
passed on all five native platforms. See the
[v1.1.0 release notes](release-notes-v1.1.0.md).

The nine assets include the five unchanged native CI archives, the independently
tested matching SDK tarball, `SHA256SUMS`, canonical `LICENSE`, and source-attributed
release manifest. GitHub's uploaded asset sizes and SHA-256 digests match the
reviewed local payloads. Local release files are under ignored
`dist/release-v1.1.0/`.

All nine public downloads and uncached Windows x64 hosted SDK/plugin acquisition,
a safe engine preview, native binary/version matching, and checksum checks
**passed**. See the [v1.1.0 distribution verification](release-verification-v1.1.0.md)
for source identity, payload hashes, timing, and verification limits.

The maintainer subsequently published
[@l3dev/pulumi-convex@1.1.0](https://www.npmjs.com/package/@l3dev/pulumi-convex/v/1.1.0)
at **2027-01-01 18:45:45 UTC**. The public npm registry lists `latest: 1.1.0`,
and the downloaded registry tarball byte-matches the reviewed release tarball.
A fresh registry-based consumer installation, runtime/declaration checks, and
uncached Windows x64 automatic acquisition and safe engine preview passed at
18:53 UTC, without Go or URL overrides. The original GitHub-only release manifest
records npm deferral at assembly time; those published asset bytes are unchanged.
No additional live Convex operations are authorized.

## Published v1.0.0 history

**GitHub v1.0.0 and @l3dev/pulumi-convex@1.0.0 are published and verified.**
At that release, npm `latest` pointed to `1.0.0`.
See the [distribution verification record](release-verification.md) for exact
source revisions, downloaded checksums, hosted-acquisition results and npm status.
No additional live Convex mutation or paid-plan upgrade is authorized by this
runbook.

## Selected release artifacts

The native provider, including the `convex.json` functions-directory fix, passed
[Offline verification 52761501930](https://github.com/l3dotdev/pulumi-convex/actions/runs/52761501930)
on all five native platforms at `256245e5234c15f5f1acd7f1434a33d1f43d0170`.
The user explicitly accepted that verification for the later documentation and
license-packaging changes; those changes do not alter native provider runtime
code, embedded assets, dependencies or native build scripts.

- The GitHub tag and SDK source are
  `92b48802bdec8e0e7de26d8e013c1caf379fd1ca`.
- The five native archives were copied unchanged from the passing CI artifacts,
  with verified source identity, native probes, byte counts and checksums.
  Local cross-compiled archives were **not** substituted: some differ from the
  native-built CI bytes.
- The exact SDK tarball contains 220 files, including the canonical MIT license.
  Its generation, tests, quality, coverage, external consumer and packaging
  checks passed locally. This is not a claim that the later SDK packaging ran
  in the earlier CI matrix.
- Release files are assembled under ignored `dist/release-v1.0.0/`, with
  `release-manifest.json` documenting both source revisions and `SHA256SUMS`
  covering the published assets. Do not publish the older 219-file tarball.
- Public GitHub downloads and uncached Windows x64 automatic SDK acquisition,
  safe engine preview, version/binary verification and wrong-checksum rejection
  passed without Go or download overrides. Task 13.4 is complete.
- The agent's initial npm publication stopped with `EOTP`. The user subsequently
  completed publication interactively. Public registry identity, `latest` tag and
  tarball integrity now match the reviewed release; the registry-downloaded
  package passed a fresh external install and uncached Windows hosted-plugin
  acquisition/engine preview with no Go or backend requests.

Future runtime changes require fresh native verification. Any approved
documentation/packaging-only exception must retain its own checks and truthful
source attribution; do not relabel an earlier CI result as execution of a later
revision.

## Earlier verification evidence

- Pinned API/client/schema/SDK and API documentation compare deterministically.
- All 54 management operations have registered public mappings, explicit
  implementation/restriction status and referenced offline tests. See the
  [generated support matrix](support.generated.md).
- The SDK passes strict consumer compilation, five Vitest behavior cases and an
  external offline pnpm tarball install with runtime/declaration/plugin-metadata
  checks. It installs neither an application CLI nor a Go toolchain.
- Handwritten Go aggregate statement coverage passes the unchanged **90%** gate
  (90.09% locally after the license packaging follow-up). Generated HTTP code and test-only fixtures are excluded;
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
  acquisition is now recorded separately above; live coverage remains partial and the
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

## Publication order (completed for v1.0.0)

This records the process used for v1.0.0. Do not rerun its publish command:
the version already exists. Future releases must select a new version.

1. Select the source revisions, including the license packaging fix. Require
   successful native verification and document any explicitly approved
   documentation/packaging-only follow-up, as above. Collect the verified native
   archives and reviewed SDK tarball. Review manifests,
   byte counts, checksums, native probes and packed contents; preserve evidence.
2. Recheck npm identity/scope rights, registry version availability, GitHub
   permissions and absence of an existing `v1.0.0` tag/release. Keep any npm
   2FA prompt interactive; never save a one-time code or token in source.
3. Create the GitHub `v1.0.0` tag/release targeting the selected commit and upload
   the five platform archives, exact SDK tarball, `SHA256SUMS`, canonical `LICENSE`
   and source-attributed release manifest.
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
   npm publish dist/release-v1.0.0/l3dev-pulumi-convex-1.0.0.tgz --access public --registry=https://registry.npmjs.org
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
