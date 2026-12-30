# Scoped live Convex verification

## Scope and safety

These local runs were explicitly authorized on 2026-12-30 using the user's
replacement throwaway-account PAT and throwaway team. The earlier personal-account
credential was not used for live calls. The local credential file is ignored and
untracked; credential values were not displayed, placed in command arguments,
committed, or copied into reports.

Source: `ae07be0a597bd68b7f790921ea3b672f9a54701f`.
Tests used the native provider protocol, actual Convex Management API and, in the
code case, the installed `convex@1.52.0` CLI on Windows. They did **not** execute a
live Pulumi engine stack or use Pulumi Cloud. The separate native CI engine suite
uses fixtures; it must not be presented as live engine verification.

Read-only preflight confirmed access to a complete, empty project list for the
configured team. Each selected case created only uniquely named, run-owned
resources and registered metadata-only cleanup receipts. No billing changes,
memberships, custom roles, custom domains, team creation, personal/team-token
creation, or broad credential/deployment suites were executed. The code case
created and revoked only its own deployment-specific key.

## Results

| Exact selection                                               | Completed at (UTC)  | Result                                    | Cleanup receipts                                           |
| ------------------------------------------------------------- | ------------------- | ----------------------------------------- | ---------------------------------------------------------- |
| `TestProjectAcceptance`                                       | 2026-12-30 12:46:03 | **PASS**, 1 passed / 0 failed / 0 skipped | 1 project deleted                                          |
| `TestDefaultEnvironmentVariableAcceptance`                    | 2026-12-30 12:46:47 | **PASS**, 1 passed / 0 failed / 0 skipped | 1 project and 2 default-variable tuples deleted            |
| `TestCodeDeploymentAcceptance`, with optional dry-run enabled | 2026-12-30 12:50:09 | **FAIL**, 0 passed / 1 failed / 0 skipped | 1 project, 1 backend and 1 deployment-specific key deleted |

This is **two passing live subsets and one failed live attempt**, not a
comprehensive live pass. Other acceptance selections were not run.

### Project

`provider/tests/acceptance/project_test.go` exercised preview, creation without
implicit deployments, read/import, name/tag update, bounded observation, no-change
diff, and deletion against Convex.

### Default variables

`provider/tests/acceptance/configuration_test.go` exercised dev/prod default
tuples in a new project, secret input/output/import classification, update,
convergence, idempotent production-tuple deletion and preservation of the
development tuple. It created no backend and requested no propagation to running
deployments.

### Code/dry-run attempt

`provider/tests/acceptance/code_deployment_test.go` reached the audit observation
at line 147, where it failed rather than suppressing unavailable safety evidence.
The preceding assertions completed:

- Created a run-owned project, production backend and restricted deployment key.
- Staged the installed application separately from the caller's checkout.
- Pushed the first tiny query and verified its returned version.
- Changed source in the owned execution copy.
- Ran optional dry-run with AuthKit canary configuration.
- Verified that the original query result and observed deployment environment
  remained unchanged after dry-run.

The subsequent audit-log read was unavailable. A separate bounded, read-only
request to the configured team's audit endpoint returned **HTTP 403** at
2026-12-30 12:50:56 UTC. No allowlisted error code was available; this observation
alone did not establish the reason. The user subsequently confirmed that audit
logs require a Pro account and this test account is free. This is a known plan
restriction, not evidence of a provider defect or permission to upgrade billing.

Consequently:

- Full dry-run integration-side-effect observation is **not verified**.
- The second source push/query, post-update release read, code-retention-on-delete
  assertion and final caller-checkout comparison were **not reached in this run**.
- The code acceptance case remains **failed**, not passed or retroactively
  skipped. Initial push/query and partial dry-run observations do not promote it
  to a successful code lifecycle.
- No automatic rerun, fallback credential, audit bypass or billing upgrade was
  attempted. A separately authorized base-code run would be new evidence and
  would not erase this failure.

## Cleanup and retained evidence

All seven recorded object receipts across the three cases ended in `deleted`.
The code attempt's cleanup ran independently of the failed test. At
2026-12-30 12:50:56 UTC a read returned HTTP 200 and a complete project list with
**zero remaining projects** in the configured team. No unrelated project was
adopted or selected for deletion.

Ignored local metadata-only reports and receipts remain under:

- `.acceptance/live-project-1798634733774/`
- `.acceptance/live-defaults-1798634801330/`
- `.acceptance/live-code-dry-run-1798634848922/`
- `.acceptance/read-only-audit-check-1798635056096/`

Reports retain test identities/counts, source commit, timestamps, failure location
and cleanup statuses, not raw stdout/stderr, response bodies or credentials.
The bootstrap PAT remains external and was not revoked by the tests.

## Release implications

This resolves some previously unverified live resource behavior but does not
clear all release gates. The failed audit-dependent case must remain visible.
Actual live Pulumi engine/code convergence and complete code acceptance still
need evidence. Hosted GitHub plugin acquisition also remains incomplete.
Restricted team creation remains disabled.

The generated support matrix's operation-level live column remains the original
offline baseline; these later scoped results are recorded here rather than
silently promoting every endpoint, authentication alternative, deployment type,
region or lifecycle edge to live-verified status.

See [release readiness](release.md), [native CI evidence](native-verification.md)
and [acceptance controls](acceptance.md).
