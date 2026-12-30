# Workspace code deployment

`CodeDeployment` owns a last-successful release receipt, **not** infrastructure
or application data. Use the explicit graph:

```text
Project → Deployment → deployment-specific DeployKey → CodeDeployment
```

The application must already be checked out and installed on the provider host.
See [workspace/source boundaries](code-workspaces.md), the
[generated API](code-deployment.generated.md), and the
[checked-out example](../examples/code-deployment/README.md).

## Verified compatibility boundary

- Application-local **convex 1.52.0**, chosen by the application's pnpm lockfile.
- Its declared Node requirement is stable **Node >=22**; the current local
  fixture host uses Node 24.15.0 on Windows. Unix runtime evidence remains a
  separate CI requirement.
- Existing hosted **prod, dev, preview and custom** deployments with matching
  deployment-specific keys. No project/preview-provisioning key or local/self-hosted
  target.
- Typecheck enable/disable, codegen enable/disable and narrowly typed index
  deletion/unstaging acknowledgments. No arbitrary flags/build commands/hooks,
  blanket `--yes`, forced provisioning or URL/admin-key argument overrides.

The installed unmodified CLI passed fixture-backed apply/dry-run cases for all
four target types, including actual bundling, TypeScript, codegen and the push
protocol. Network hooks exist **only in compatibility tests**: every request is
routed to a loopback fixture and non-fixture sockets are rejected.

`--skip-workos-check` is mandatory and version-gated. The protected preflight
canary proves raw dry-run without it can reach AuthKit mutations before pushing.
Unsupported CLI versions/settings fail rather than assuming the hidden flag
remains safe. Fixtures do not establish live server behavior or permission grants.

## Lifecycle

| Callback                        | Behavior                                                                                                                                    |
| ------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------- |
| Check/Diff                      | Inspect local declared files/installed metadata; compute intent; no deployment CLI or remote validation                                     |
| Create/update apply             | Validate explicit key/target, stage reviewed bytes, probe Node, run the installed CLI once when release intent changes                      |
| Auth/preview/timeout-only apply | Update local policy without a code push; changed destructive acknowledgments are new release intent                                         |
| Preview, option false           | No CLI or target read                                                                                                                       |
| Preview, option true            | Genuine create/update callbacks validate known prerequisites with `deploy --dry-run`; unknown prerequisites visibly skip without old values |
| Read                            | Supported cloud target existence read only; no local file/runtime inspection or CLI                                                         |
| Delete                          | Forget code state; no code clearing, backend deletion, key revocation or inverse operation                                                  |
| Import/static lookup            | Rejected: metadata cannot reconstruct sources, dependencies or original release fingerprint                                                 |

No-change previews need not invoke create/update callbacks, so opt-in validation
is not promised on every preview. Option/key-only updates can validate during
preview but do not push during apply. Known missing/invalid local inputs still
fail planning even when a target/key prerequisite is unknown.

`lastAppliedFingerprint`, `appliedAt` and `appliedCliVersion` change only after a
confirmed real push. Preview success, local hashes, and remote timestamps do not
manufacture completion. Refresh preserves historical evidence rather than
claiming full code drift detection.

## Uncertainty, secrets and cancellation

CLI output is bounded and redacted (full key, bare token and common URL-escaped
forms) before diagnostics. Process commands have secret-safe formatting; keys
are never command-line arguments. There is no saved-login/provider-token/ambient
CI credential fallback.

The runner is noninteractive and bounded. Unix uses a process group; Windows
starts suspended, assigns a kill-on-close job, then resumes the main thread.
Cancellation attempts to terminate the whole contained tree, including Node
children, before private credential/staging cleanup.

A started failure or timeout may follow remote work. Partial state retains the
attempted intent and any previous successful fingerprint. Same-intent retry
remains an error without another push, including after refresh. Inspect remotely
then deliberately change source or `redeployTrigger` to execute again. Returning
to an earlier source after an uncertain push requires a new confirming push,
not reuse of old success as proof of rollback.

The provider adds no blind subprocess retry; the upstream CLI has its own
version-specific request behavior. State loss/forced replacement can lose
execution evidence. One code owner per target is supported; same-process pushes
are serialized, while other stacks/CI jobs require external coordination.

Reapplying an old revision is another deployment, **not** data, schema-transition,
index or integration rollback. Application evaluation is trusted code, not a
security sandbox. Abrupt host termination may leave private temporary files.
A [live code/dry-run attempt](live-verification.md) pushed and queried its first
release, but failed at its Pro-only audit observation on a free account. Cleanup
completed. It is not a passing full code lifecycle or complete preview-safety
observation; later assertions were not reached.
A separately authorized base-code run, with optional dry-run disabled, passed
both source pushes/queries, release read, retained code after receipt deletion,
checkout preservation and cleanup. This is native protocol/API/CLI evidence,
not a live Pulumi engine or audit-dependent preview pass.
