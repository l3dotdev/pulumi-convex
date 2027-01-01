# v1.1.0 distribution verification

## Publication status

- [GitHub v1.1.0](https://github.com/l3dotdev/pulumi-convex/releases/tag/v1.1.0)
  was published at **2027-01-01 14:48:31 UTC**, with five native archives, the
  matching SDK tarball, MIT license, checksums, and release manifest (nine assets).
- [@l3dev/pulumi-convex@1.1.0](https://www.npmjs.com/package/@l3dev/pulumi-convex/v/1.1.0)
  was published by the maintainer at **2027-01-01 18:45:45 UTC**. Public registry
  metadata observed at **18:51:08 UTC** lists `latest: 1.1.0` and the reviewed
  SDK's exact SHA-512 integrity.
- Public asset integrity and uncached Windows x64 SDK/plugin acquisition and
  safe engine preview **passed** at 14:48 UTC.
- A fresh registry-based consumer installation, runtime/declaration checks, and
  uncached Windows x64 automatic plugin acquisition and safe preview **passed**
  at 18:53 UTC, without Go, URL overrides, or live Convex requests.

The initial npm authentication check returned HTTP 401; login resolved that
blocker. The agent's later exact-tarball publication attempt stopped with
`EOTP`. The maintainer then completed publication through the interactive
authentication flow. Earlier registry reads, including the uncached read at
18:44:36 UTC, still showed no 1.1.0; the later read confirmed publication.
The agent did not repeat publishing or mutate dist-tags during verification.
No token, OTP, or authentication URL is recorded here.

## Source and native verification

The release tag, native source, and SDK source all identify
`2ee242e84cf91b26764f194b51251e40ddcaa409`.

[Offline verification 53146652590](https://github.com/l3dotdev/pulumi-convex/actions/runs/53146652590)
passed on Windows amd64, Linux amd64/arm64, and Darwin amd64/arm64, completing at
**2027-01-01 14:28:24 UTC**. All five jobs passed generation, contract, quality,
ordinary tests, SDK, coverage, pinned CLI compatibility, the complete engine
suite, package checks, native archive/version probes, and acquisition fixtures.
Linux/macOS race checks passed; the Windows CI race step was skipped. Live
acceptance cases visibly skipped.

Each downloaded CI manifest identified a clean checkout of that exact commit,
the matching target and version, and a passing native version probe. Archive
bytes, sizes, SHA-256 checksums, and root executable names were checked before
copying the five archives unchanged into the release. No local cross-compiled
archive or renamed v1.0.0 binary was substituted.

The SDK was compiled and packed locally from the same clean verified commit.
The exact release tarball contains 220 files, including the canonical MIT
license. It was independently installed in an external offline consumer using a
frozen lockfile derived from reviewed registry resolutions, with an empty
metadata cache and no workspace link. Runtime, version, plugin metadata, and
strict declarations, including the new scheduling inputs, passed. These
exact-tarball checks are local evidence, not a claim that this tarball was
uploaded by CI.

## Published payloads

| Payload       |    Bytes | SHA-256                                                            |
| ------------- | -------: | ------------------------------------------------------------------ |
| Windows amd64 | 14341396 | `a24f0bdcf6b385ce9940d65357bb201ec971eff918ca328d765bd03948655e78` |
| Linux amd64   | 14209888 | `3d1ea41fc8a9f419a351e3959da8b87b1200375c0914eff575005253c74ec268` |
| Linux arm64   | 12810985 | `d973bf4883278549a605f4b2336cf04ac13124da7bf1b71c3413f63fa76236fa` |
| Darwin amd64  | 14492090 | `410ea605a5e949666f6ea3114af7b300b2d51543f675420f8f5d2f8201f379b5` |
| Darwin arm64  | 13429677 | `4e9bbaeaac214ba5c55cf596df6ae90ea6900433d98a77c6ccc4168839ab997e` |
| SDK tarball   |    66461 | `03ff7c08a7505b71df514ebfd846e9ef163cf8edb39bfb69ac0a498db0b49dcc` |

Native files are named `pulumi-resource-convex-v1.1.0-<target>.tar.gz`; the SDK is
`l3dev-pulumi-convex-1.1.0.tgz`. GitHub's uploaded asset sizes and SHA-256 digests
matched all nine reviewed files before the draft was published.
`SHA256SUMS` covers the five archives, SDK, license, and release manifest.
The manifest records source, CI evidence artifact IDs, and SDK SHA-512 integrity;
it is metadata, **not a signed provenance attestation**.

## Actual GitHub-hosted acquisition

The real-host test passed on Windows x64 between
**2027-01-01 14:48:34 and 14:48:54 UTC**:

1. Downloaded all nine assets from public GitHub release URLs without an
   authentication token. Every response was HTTP 200 and every file byte-matched
   the reviewed local payload. All eight `SHA256SUMS` entries matched.
2. Installed the actual downloaded SDK tarball into a new external consumer
   using frozen, offline dependency installation and no workspace SDK link.
3. Ran a real Pulumi preview with an isolated local file backend, an empty plugin
   home, no ambient plugin, no Go in the child PATH, and no download-URL override.
4. The installed SDK automatically acquired Windows x64 provider version 1.1.0
   from GitHub. The executable byte-matched the native CI archive and returned
   the expected version.
5. A separate empty plugin home passed explicit real-host installation with the
   expected archive checksum. Another empty home rejected a deliberately wrong
   checksum with a checksum-specific failure.
6. The strict loopback Management API fixture observed **zero requests**. No
   live Convex operation or npm publication was performed. Temporary consumer
   and plugin homes were removed.

The acquired Windows binary's SHA-256 is
`18bb6cd210ce000b5bc2f2716dcee71ecd260f7d0fb7ee2e7e3e016ab035bc14`.
Metadata-only results are retained under ignored
`.acceptance/release-v1.1.0-hosted/packed-acquisition.json`; assembled assets are
under ignored `dist/release-v1.1.0/`.

Downloading Linux/macOS assets on Windows verifies hosted integrity, not native
execution. Their native execution evidence is the passing CI matrix above.
The existing [live verification limitations](live-verification.md) are unchanged:
there was no new live acceptance run, live Pulumi-engine convergence remains
unverified, and restricted team creation remains disabled.

## Published npm consumer verification

The post-publication test passed between
**2027-01-01 18:52:53 and 18:53:13 UTC**:

- The public registry identified `@l3dev/pulumi-convex@1.1.0`, published at
  18:45:45 UTC, with `latest: 1.1.0`.
- Downloaded the actual registry tarball and byte-compared it against the reviewed
  66,461-byte GitHub release payload. SHA-256 matched the payload table above;
  registry SHA-1 was `c253c99e79ea97d5222be2bd7d4e6f5dc1cf43a3`, and SHA-512
  integrity was
  `sha512-ueKqMxAUhIigeXlousDmQzN544qmUAAUWyXwmJ5jPx8FTcOUroAZOJEBCZwD0z6RDpyTdRe6wsB+mr2EWBairg==`.
- Installed by registry name/version and registry tarball resolution in a fresh
  external consumer using an independent frozen lockfile. Dependency resolutions
  reused the reviewed workspace lock and populated pnpm store, but the SDK was a
  registry dependency, not a local tarball dependency or workspace link. Package
  lifecycle scripts were disabled.
- The installed package's version, canonical MIT license, runtime bindings, plugin
  metadata, and strict declarations for the new scheduling inputs passed.
- Its metadata automatically acquired Windows provider 1.1.0 from GitHub into an
  empty plugin home, with no ambient provider, Go in the child PATH, or URL
  override. The executable byte-matched the native CI build and reported 1.1.0.
- A real preview against an isolated local file backend passed. The strict
  loopback Management API fixture observed zero requests; no live Convex call
  was performed.
- Temporary consumer and plugin homes were removed. Metadata-only evidence is
  retained in ignored
  `.acceptance/release-v1.1.0-hosted/registry-acquisition.json`.

The initial GitHub-only release manifest accurately records npm deferral at
assembly time. Its published bytes were not overwritten after npm publication;
this record documents the later registry status and verification separately.
