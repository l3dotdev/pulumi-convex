# v1.0.0 distribution verification

## Publication status

- [GitHub v1.0.0](https://github.com/l3dotdev/pulumi-convex/releases/tag/v1.0.0):
  **published**, with five native archives, the reviewed SDK tarball, MIT license,
  checksums and release manifest (nine assets).
- [@l3dev/pulumi-convex@1.0.0](https://www.npmjs.com/package/@l3dev/pulumi-convex):
  **published** by the user at **2026-12-30 14:31:18 UTC**, with `latest` pointing
  to `1.0.0`. Public registry metadata and the downloaded tarball match the
  reviewed release payload exactly.
- The post-publication registry-consumer and uncached Windows x64 hosted-plugin
  acquisition/engine-preview checks **passed** at 14:32 UTC, with no Go,
  download overrides, backend requests or live Convex calls.
- OpenSpec implementation progress is **83/83**, including task 13.4.

The earlier agent publish attempt at 14:25 UTC stopped with `EOTP`, and the
subsequent version lookup returned HTTP 404. That failed attempt remains a
separate historical observation; the user then completed publication through
the normal interactive authentication flow. No OTP, token or authentication link
is recorded here.

## Source and native verification

Native CI [52761501930](https://github.com/l3dotdev/pulumi-convex/actions/runs/52761501930)
passed on Windows amd64, Linux amd64/arm64 and Darwin amd64/arm64 at
`256245e5234c15f5f1acd7f1434a33d1f43d0170`.
Each job passed ordinary quality/generation/tests, the complete engine suite,
pinned CLI compatibility, native archive/version probing and acquisition
fixtures. Linux/macOS race checks passed; the Windows race step was skipped.

The release tag and SDK source are
`92b48802bdec8e0e7de26d8e013c1caf379fd1ca`.
The user explicitly accepted the earlier native verification for the subsequent
documentation/license-packaging-only changes. A source comparison confirmed no
changes to provider runtime/embedded assets, native module dependencies or
native build scripts.

All five CI evidence bundles were downloaded. Their native archive bytes,
checksums, sizes, clean source identity and passing native version probes were
verified. Those **exact CI archives** were published. Local cross-compiled builds
were not used because some did not byte-match the native CI builds.

The license-enabled SDK passed local generation, unit tests, lint, formatting,
strict TypeScript, 90.09% handwritten Go coverage, and external tarball checks.
Its 220-file tarball includes the canonical `LICENSE`. These later packaging
checks were local, not a rerun of the five-platform matrix.

## Published payloads

| Payload                      |    Bytes | SHA-256                                                            |
| ---------------------------- | -------: | ------------------------------------------------------------------ |
| Windows amd64                | 14315567 | `85d395f12a96d83fcbf515334fd49c1d65ecf706622d76edf597f02b33cef1c1` |
| Linux amd64                  | 14181728 | `6d1f032b3045dd426f881562d68df61663008598d32ea190ec33fd95dcd8a7a5` |
| Linux arm64                  | 12787571 | `ec8dedc4f9be08199d613f99a774a4ae7ea7cb6fae043e279a4fa7345d467224` |
| Darwin amd64                 | 14458549 | `5938caa8e38e08d26919df10023c558f386c0dd4d06f7604a137a8cf800b693f` |
| Darwin arm64                 | 13404518 | `c618f2cee680ce6b43595d363ee0ee0f8959e6d0f609362502c5d94b48769eb0` |
| SDK tarball (GitHub and npm) |    65334 | `b55a432fe3e29ea65ad1e76637ea152b6bd32ebfccacd4c4a8908866b9560d9a` |

Native names are `pulumi-resource-convex-v1.0.0-<target>.tar.gz`; the SDK is
`l3dev-pulumi-convex-1.0.0.tgz`. Public `SHA256SUMS` and `release-manifest.json`
also identify the license and manifest. The manifest is metadata, not a signed
attestation.

## Actual GitHub-hosted acquisition

The real-host test passed on Windows x64 between
**2026-12-30 14:23:52 and 14:24:19 UTC**:

1. Downloaded every public GitHub release asset and matched the reviewed bytes
   and checksums, including all five native archives.
2. Installed the exact packed SDK into a temporary consumer outside the
   repository, with a frozen independent lockfile and no workspace SDK links.
   Dependency installation was offline using previously locked content.
3. Ran a real Pulumi preview with a local file backend, a fresh plugin home and
   no ambient plugin, Go executable or download-URL override. Runtime lookup
   confirmed Go was unavailable in the child PATH.
4. Allowed the installed SDK metadata to acquire Windows x64 version 1.0.0 from
   **GitHub**, not a loopback archive server. The executable matched the CI-built
   binary and returned the expected version.
5. Verified an explicit real-host install with the expected archive checksum and
   rejection of a deliberately incorrect checksum using separate plugin homes.
6. Observed **zero** backend requests and no live Convex calls. A strict loopback
   API endpoint would have rejected any unexpected request; only preview ran.

Downloading Linux/macOS archives on Windows verifies hosted integrity, not
native execution. Their native execution evidence is the passing CI run above.
Metadata-only local reports are retained under ignored
`.acceptance/release-v1.0.0-hosted/`; temporary consumer/plugin homes were removed.

## Published npm consumer verification

The post-publication test ran between **2026-12-30 14:31:57 and 14:32:15 UTC**.
The registry name, version, `latest` tag and integrity were independently confirmed
at 14:32:39 UTC:

- Package: `@l3dev/pulumi-convex`, version `1.0.0`, `latest: 1.0.0`.
- Registry SHA-512 integrity:
  `sha512-SU23VZiMa5FekPOmGE6h6AmooGphZ0jiahE5vcC469FiCKQaq57Ql2tx0oPRtivl5Gx12DE7Nr2vOpkrtnIW1w==`.
- Registry SHA-1 shasum: `a4964882e5bc438a1881e048c5549e1020acb632`.
- The public registry tarball was downloaded and byte-compared against the
  reviewed 65,334-byte release tarball, then installed into a fresh external
  consumer. Only dependency installation reused the previously locked offline
  pnpm store; there was no workspace SDK link or preinstalled provider.
- The installed package contained the canonical MIT license. Its metadata
  automatically acquired version 1.0.0 from GitHub using an empty plugin home,
  with no Go executable or URL overrides in the child environment.
- A real Pulumi preview using a local file backend completed successfully.
  The acquired Windows executable matched the CI-built binary and returned
  version 1.0.0. There were zero backend requests and no live Convex calls.
- Temporary consumer/plugin homes were removed. Metadata-only reports
  `registry-acquisition.json` and `npm-published.json` are retained under the
  ignored evidence directory above, separately from the earlier EOTP attempt.

Do not republish or overwrite version 1.0.0. Future changes need a new version and
their own release checks.

The known [live verification limitations](live-verification.md) remain unchanged:
the Pro-only audit-dependent attempt failed, live Pulumi-engine convergence is
unverified, and restricted team creation remains disabled. No additional live
mutation was performed during distribution checks.
