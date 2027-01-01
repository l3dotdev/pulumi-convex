# v1.1.0 distribution verification

## Publication status

- [GitHub v1.1.0](https://github.com/l3dotdev/pulumi-convex/releases/tag/v1.1.0)
  was published at **2027-01-01 14:48:31 UTC**, with five native archives, the
  matching SDK tarball, MIT license, checksums, and release manifest (nine assets).
- **npm publication is deferred to the maintainer.** No npm publish command or
  dist-tag update was performed. The attached SDK tarball is ready for later
  manual publication; do not substitute a newly packed directory.
- Public asset integrity and uncached Windows x64 SDK/plugin acquisition and
  safe engine preview **passed** at 14:48 UTC.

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
