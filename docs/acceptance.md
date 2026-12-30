# Acceptance safety and opt-ins

**Live acceptance is not run by ordinary verification.** `pnpm test:acceptance`
prints NOT RUN unless `CONVEX_ACCEPTANCE=1`. Direct tagged tests also enforce the
gate. `CONVEX_ACCEPTANCE_DRY_RUN=1` always produces NOT RUN before creating a
client, receipt, or remote object; it is not a deployment rehearsal.

An explicitly enabled ordinary run requires:

| Variable                             | Purpose                                                      |
| ------------------------------------ | ------------------------------------------------------------ |
| `CONVEX_ACCEPTANCE=1`                | Request live acceptance                                      |
| `CONVEX_ACCEPTANCE_DEDICATED_TEAM=1` | Acknowledge a dedicated disposable team/service account      |
| `CONVEX_ACCEPTANCE_TEAM_ID`          | Canonical nonnegative decimal team ID                        |
| `CONVEX_ACCEPTANCE_ACCESS_TOKEN`     | Independent acceptance credential; no ambient-token fallback |
| `CONVEX_ACCEPTANCE_RECORDS_DIR`      | Absolute persistent directory for cleanup receipts           |

Optional `CONVEX_ACCEPTANCE_TIMEOUT_SECONDS` bounds the run (default 600, maximum
1800). `CONVEX_ACCEPTANCE_ENDPOINT` can select an explicitly intended HTTPS test
endpoint. `CONVEX_ACCEPTANCE_CREDENTIAL_CONTEXT` declares the credential family;
ownership-sensitive cases must additionally validate it.

Additional scopes require their own opt-in:

- Privileged token/member/role/recovery tests: `CONVEX_ACCEPTANCE_PRIVILEGED=1`.
- Custom-role tests additionally require `CONVEX_ACCEPTANCE_ROLES=1`. They create
  a new unassigned role in the dedicated team, never adopt a shared role or
  change memberships to manufacture an in-use condition.
- Credential cases additionally require `CONVEX_ACCEPTANCE_CREDENTIALS=1`,
  `CONVEX_ACCEPTANCE_DEDICATED_ACCOUNT=1`, and
  `CONVEX_ACCEPTANCE_CREDENTIAL_CONTEXT=personalAccessToken`. The independent
  bootstrap PAT must belong to a dedicated disposable account: a PAT's access
  is not confined to the dedicated team. These checks precede parent creation.
- Restricted integration tests: privileged opt-in plus
  `CONVEX_ACCEPTANCE_RESTRICTED=1` and the operation's actual approval/workflow.
- Workspace code tests: `CONVEX_ACCEPTANCE_CODE=1` plus all credential gates
  above, because the case creates and revokes its own deployment-specific key.
  Optional validation additionally requires `CONVEX_ACCEPTANCE_CODE_DRY_RUN=1`.
- Custom-domain attachments additionally require `CONVEX_ACCEPTANCE_DOMAINS=1`
  and `CONVEX_ACCEPTANCE_DOMAIN_SUFFIX` set to a DNS suffix you explicitly own
  and authorize for disposable unique subdomains. The case creates a run-owned
  project/backend and an attachment, but never creates DNS records or triggers
  revalidation. Missing domain opt-in is a visible skip.

Flags express testing intent, not remote privilege. Never supply these secrets to
untrusted fork/PR code. No test is authorized merely by its code being present.

## Ownership and cleanup

Each test run gets a random run identity and durably issues unique resource names
before they can be used in a creation request. As soon
as a creation returns a known ID, including partial success, the test must call
`Track` before further requests. Only issued names, the dedicated team, known
resource kinds, and validated metadata IDs can enter the cleanup registry.
Cleanup traverses only those recorded identities in reverse order; it never
scans the account or reads a saved journal to decide what to delete.

Receipts are atomically written and synchronized after registration and cleanup.
They contain metadata and cleanup status, never access tokens, variable values,
raw bodies, or raw error messages. Known in-memory ownership is retained if a
journal write fails so immediate cleanup can still be attempted. Failed cleanup
is not blindly replayed: it remains a failure requiring manual attention.

Cleanup has an independent bounded context, even when the test failed or timed
out. Keep the receipts directory until cleanup has been reviewed. An ambiguous
create with no known ID can still require manual inspection using the run's
unique names; the harness does not claim exactly-once remote effects.

## Current cases and evidence

The [2026-12-30 scoped live results](live-verification.md) record passing project,
default-variable and separately authorized base-code cases, and a **failed** optional code/dry-run attempt at its
audit observation (HTTP 403), with successful run-owned cleanup. Those tests use
the real provider protocol/API/CLI, not a live Pulumi engine stack. All broader
subsets remain unrun; no comprehensive live pass is claimed.

The ordinary Project case exercises the native resource's create, read/import,
metadata update, convergence, and delete with immediate identity recording.
Project deletion can cascade to unmanaged deployments, so the test creates a
new empty run-owned project, never adopts an existing production project.

Ordinary Deployment cases cover all four cloud types in fresh run-owned
projects, authoritative URLs, read/import, logging override/reset, expiration
clear, no-op refresh, and idempotent deletion. The development case also moves
the backend between two newly created same-team projects with explicit consent.
Both projects are recorded before the backend, so reverse cleanup removes the
backend first. These cases can create billable backends and require suitable
permissions/entitlements; no live result is claimed merely because they compile.

The ordinary default-variable case owns a new project and one shared variable
name across dev/prod. It verifies secret import, value update, convergence,
type-isolated deletion, and preservation of the other type. It does not enable
propagation to running deployments. The separately gated domain case exercises
attachment/read/import/convergence/idempotent deletion on a new run-owned
backend, without waiting for external DNS verification.

Offline engine cases cover domain import and replacement ordering, asynchronous
verification refresh, default-variable drift/replacement/propagation submission,
and encrypted input/output checkpoint storage. These are fixture results, not
evidence of live DNS verification or rollout completion.

Harness unit tests use local fixtures to prove disabled/dry-run behavior, separate
scope gating, durable secret-free records, bounded polling, reverse cleanup,
foreign-identity rejection, and failure handling. That evidence is not a live
Convex pass. Additional family cases are introduced with their implementations.

## Credential cases (present, not live-run)

The separately gated credential suite covers DeployKey, PreviewDeployKey,
PersonalAccessToken, and TeamAccessToken. Deployment/preview scopes are newly
created, recorded run-owned parents. PAT/team scopes require the dedicated
account/team acknowledgment; existing tokens are never adopted for the tests.
The bootstrap credential remains external and is never replaced with a child.

Each case issues two distinct run-owned names with explicit bounded expiration,
checks refresh secret retention and metadata-only import, verifies no-op diffs,
then creates the replacement before deleting its predecessor. These are native
protocol acceptance cases; offline real-engine tests separately establish
Pulumi replacement ordering. Every known credential identity, including partial
success, is journaled immediately before subsequent assertions or calls.

Cleanup retains any one-time secret only in memory. It lists metadata in the
recorded scope and uses the shared verified secret/unique-name selector and
active-bootstrap guard, never a listed numeric ID as an invented delete
selector. Deployment/preview credentials must have a recorded run-owned parent.
Independent bounded cleanup contexts still work after run cancellation.
Lost/unusable secrets or uncorrelated creates can require manual remediation;
there is no blind replay or guessed account-wide cleanup.

Only PAT-based live contexts are covered by these cases. Other documented
credential contexts and OAuth restrictions have offline protocol coverage, not
claimed live evidence. Receipt files never store child/bootstrap tokens or raw
errors. Disabled/dry-run runs are **NOT RUN**, not successful Convex acceptance.

See the [rotation example](../examples/credential-rotation/README.md) for explicit
bootstrap authentication, optional broader-scope child tokens, fixed-name
downtime, metadata-only imports, and non-replay guidance.

## Custom-role case (present, not live-run)

The role case exercises typed 201 creation, paginated read/import, stable-ID
permission/name update, unchanged reapply diff, and idempotent deletion. Its
initial exact project-tag rule is never assigned to a member; the update clears
the statement array instead of broadening access. Immediate metadata-only
receipts restrict cleanup to that run-owned team/role ID.

An external assignment causing `CustomRoleInUse` remains a cleanup failure
requiring explicit remediation. Neither the case nor its cleanup callback
reassigns, detaches, invites, or removes members. Offline protocol/engine cases
provide the rejection and uncertain-update evidence without modifying live
memberships. See [custom-role semantics](custom-roles.md).

## Code case (base lifecycle passed; audit-dependent attempt failed)

The code case creates only journaled run-owned project/backend/key identities.
It copies the separately installed `examples/code-workspace`, deploys a tiny
query, changes the source in that copy and verifies both function results.
Read preserves release evidence; deleting the receipt must retain the query.
The caller's tracked source/configuration is compared before and after execution.

Optional dry-run occurs between releases with AuthKit canary configuration.
It checks that old function behavior and the observable deployment environment
remain unchanged, then rejects WorkOS integration actions in the bounded,
complete audit page. Missing audit/environment access fails the observation
rather than claiming safety. These are observational checks, not proof of
every possible backend side effect; the exact CLI compatibility fixtures remain
required. Values stay in memory and never enter journals or diagnostic output.

One authorized code/dry-run attempt reached its audit read, was denied, and
failed with completed cleanup; see the scoped live report. Its initial push and
partial dry-run checks are not a complete passing code acceptance result.
A separate user-authorized run with optional dry-run disabled passed both source
push/query checks, release read, code retention on receipt deletion, caller
checkout preservation, and resource cleanup. It does not change the failed
audit-dependent result or establish live engine convergence.
Disabled tagged execution still reports **NOT RUN** before creating a client or
remote identity.

## Manual CI and evidence

`.github/workflows/acceptance.yml` is dispatch-only. It requires the explicit
mutation acknowledgment, the repository default branch, and a separately named
`convex-live-<scope>` environment. Repository administrators must configure
required reviewers for each environment, dedicated-team/account/context/team-ID
variables, and only that environment's independent acceptance token secret.
Domain scope additionally requires the owned suffix variable. Never provide
these secrets at repository scope or to fork code. Dependency installation runs
before secrets are available to the acceptance step.

`pnpm test:acceptance:report` validates `CONVEX_ACCEPTANCE_SCOPE` and selects only
the implemented subset. It clears unrelated privilege-family opt-ins. Selecting
code/code-dry-run requests the stronger credential gates but does not supply the
dedicated account/team acknowledgments. Restricted selection remains **NOT RUN**;
acknowledgment cannot enable a guarded operation.

The runner records only test identities/counts/status and CLI/version metadata
under ignored `coverage/acceptance/report.json`, never raw stdout/stderr or
secret observations. `not-run`, `passed-with-skips`, `passed-subset` and `failed`
remain distinct; no result claims comprehensive live coverage. Zero selected
tests fails instead of passing vacuously. Cleanup journals remain separate
metadata-only artifacts requiring review after any failure. No manual CI
acceptance job has been dispatched.
