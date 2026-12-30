# Native offline verification evidence

The newer five-platform run at `256245e` and the published GitHub v1.0.0 assets
are recorded in [distribution verification](release-verification.md). The run,
checksums and unresolved items below are the preserved earlier `f818e7e` baseline.

## Verified run

[Offline verification 52640802203](https://github.com/l3dotdev/pulumi-convex/actions/runs/52640802203)
completed **successfully on all five supported native targets**.

- Source: `f818e7e6e093ac0a0d926a5f0ec644f95b99d918`.
- Workflow: `.github/workflows/offline.yml`, push event, attempt 1.
- Started: 2026-12-29 23:54 UTC; final update: 2026-12-30 00:38 UTC.
- Every job checked out the source, used frozen dependency installation, and
  passed the final tracked-file no-rewrite check.
- Tools: Node 24.15.0, pnpm 10.24.0, Go 1.27.5, Pulumi CLI 3.272.0.
  Pulumi archives were checksum-pinned and executable architecture/version
  verified on each runner, including both ARM64 runners.

This is evidence for that source commit, not a claim that future revisions
inherit its results. The earlier failed runs and local 20-minute engine timeout
remain failed attempts; this successful rerun does not relabel them.

## Native results

| Target        | GitHub job                                                                                          | Handwritten Go coverage | Complete engine suite | Native race checks                             |
| ------------- | --------------------------------------------------------------------------------------------------- | ----------------------- | --------------------- | ---------------------------------------------- |
| Windows amd64 | [162901823813](https://github.com/l3dotdev/pulumi-convex/actions/runs/52640802203/job/162901823813) | 90.04% (5630/6253)      | PASS, 1470.793s       | NOT RUN; Windows CI excludes the cgo race step |
| Linux amd64   | [162901823667](https://github.com/l3dotdev/pulumi-convex/actions/runs/52640802203/job/162901823667) | 90.29% (5543/6139)      | PASS, 442.561s        | PASS                                           |
| Linux arm64   | [162901823748](https://github.com/l3dotdev/pulumi-convex/actions/runs/52640802203/job/162901823748) | 90.29% (5543/6139)      | PASS, 446.189s        | PASS                                           |
| Darwin amd64  | [162901823255](https://github.com/l3dotdev/pulumi-convex/actions/runs/52640802203/job/162901823255) | 90.29% (5543/6139)      | PASS, 1402.669s       | PASS                                           |
| Darwin arm64  | [162901823662](https://github.com/l3dotdev/pulumi-convex/actions/runs/52640802203/job/162901823662) | 90.26% (5541/6139)      | PASS, 520.687s        | PASS                                           |

Each native job also passed:

- Deterministic API/client/schema/SDK/query/code/support generation and operation
  accounting, including the pinned 54-operation contract.
- Go vet/golangci-lint, actionlint, Oxlint, Prettier/gofmt, and strict TypeScript.
- Tooling negative fixtures, Go unit/HTTP/process/protocol tests, SDK behavior
  tests, and the unchanged handwritten Go 90% aggregate coverage gate.
  Handwritten SDK runtime-overlay coverage remains not applicable: no production
  overlays exist; generated bindings are excluded, not counted as covered.
- The pinned real `convex@1.52.0` apply/dry-run compatibility and installed-pnpm
  workspace fixtures, including guarded integration preflight.
- Complete real-engine infrastructure, credential, operation, code lifecycle,
  and public TypeScript example suites, not just selected smoke tests.
- An external tarball consumer with an independent frozen lockfile, offline
  installation and an empty registry metadata cache; runtime and declaration
  resolution do not rely on workspace package symlinks.
- Native archive build/version probing, empty-plugin-home explicit acquisition,
  wrong-checksum rejection, and packed-SDK automatic acquisition plus real
  engine preview with Go absent from the curated child PATH.
- Nine visibly skipped acceptance cases per job: **0 live cases passed, 9
  skipped**, not a live acceptance pass.

The archive acquisition fixtures redirect only the configured GitHub URL
template to a test loopback host. They prove actual SDK routing/platform/version
selection and native execution, **not acquisition from GitHub Releases**.

## Downloaded artifact integrity

All five uploaded evidence artifacts were downloaded after completion.
For each native archive, the locally recomputed SHA-256 and byte count matched
both `artifacts.json` and `SHA256SUMS`. Metadata records the source commit above,
`sourceTree: "clean-commit"`, `nativeVersionProbe: "passed"`, `published: false`,
and `provenanceStatus: "candidate-metadata-only-not-an-attestation"`.

Archive names are `pulumi-resource-convex-v1.0.0-<target>.tar.gz`.

| Target        | Archive bytes | SHA-256                                                            |
| ------------- | ------------- | ------------------------------------------------------------------ |
| Windows amd64 | 14310722      | `7e414af8b0ae6cb9038c924be36755105c02f6236142a78bee4f1f5b69c545cf` |
| Linux amd64   | 14177285      | `6f308d9c19aee0efc8bd0e1f0789bfb81fc51ce0fea9b400d0b055a502dc080b` |
| Linux arm64   | 12786421      | `0a3fd52164667ad8cadffbc763a1464287feaa0db627948cf3a37f8b31723675` |
| Darwin amd64  | 14458650      | `bab51cafc50087291e087bcefea4727564bd515f00dcc488426867eba85c66f7` |
| Darwin arm64  | 13402808      | `50d1ce873504b1acf118992c7114390452430132add3fa28d860146302971523` |

Evidence artifacts are named `offline-evidence-<target>` and have a 14-day
retention policy. These checksums identify the downloaded native payloads, not
an npm package or a signed provenance attestation. The metadata's intended
`provenanceWorkflow` is candidate preparation configuration; this run actually
executed `offline.yml`, not the manually dispatched candidate workflow.

## Still unresolved

- Actual GitHub-hosted native assets and real-host uncached SDK acquisition.
  No GitHub release, tag, npm package, or attestation was created by this work.
  A read of the repository's `releases/tags/v1.0.0` GitHub API endpoint at
  **2026-12-30 00:47:13 UTC** returned HTTP 404.
- First-release version approval, npm scope/publishing authority and any actual
  publication/provenance procedure.
- Live Convex verification, including privileged subsets and code activation.
  Restricted team creation remains unconditionally disabled without verified
  approved integration authentication.
- The [separate requirement review](readiness-review.md) accounts for all 80
  requirements and 152 scenarios with these unresolved restrictions; a green
  offline matrix alone is not a declaration of distribution readiness.

See [release readiness](release.md) and the [support matrix](support.generated.md).
