# Offline fixture tests

`testutil.NewAPI(t)` starts a loopback Management API fixture. Register each
allowed method/path with `Handle`; named Go ServeMux path values are supported.
Unregistered requests report an error to the owning test and return HTTP 500.
There is no fallback to the real Convex API.

Use the fixture's `Options(token)` for the handwritten Management client, or its
guarded `Client()` / `Transport()` for lower-level HTTP tests. These transports
reject other origins before making a socket connection, disable environment
proxies, and guard the dial destination as well. The HTTP client rejects
redirects. Tests prove external hosts (including a production-looking URL) are
blocked without contacting the destination.

Request records are deep-copy snapshots with method, path, exact query, headers,
and bounded body bytes. Credential/cookie headers are redacted in records, while
handlers can assert original fixture headers. Bodies can contain fixture
sentinels: do not dump complete records into diagnostics. `WriteCount()` helps
assert that management previews and no-op applies do not mutate.

This is an explicit-client network guard, not a sandbox or a machine-wide
firewall. All test HTTP clients must use it; arbitrary sockets and subprocess
networking need their own controlled runner/network boundary. Real-engine and
CLI suites are added alongside their implementations, separately from these
HTTP fixtures. Live acceptance remains explicitly gated and not run by default.
See [acceptance safeguards](acceptance.md) for current resource cases,
dedicated-team requirements, separate privilege opt-ins, and cleanup receipts.

## Real Pulumi engine

`pnpm test:engine` runs the installed Pulumi CLI (including 3.272.0 and 3.284.0) through
Automation API, using an inline fixture program rather than SDK mocks. It builds
the native plugin into an isolated `PULUMI_HOME`, uses a private file backend,
and verifies preview, update, refresh, and destroy through the engine.
No Go consumer SDK is generated or published; the inline Go program is test
infrastructure only.

Automatic plugin acquisition, ambient plugins, update checks, public notification
fetching (`PULUMI_HIDE_NOTIFICATIONS`), cloud credentials,
and ambient Convex credentials are disabled/cleared for child CLI operations.
Outbound HTTP proxy traffic is sent to the rejecting fixture, while loopback RPC
and fixture traffic remain allowed. Test directories include spaces to exercise
Windows-safe invocation. Cleanup only destroys/removes the unique local fixture
stack. The harness never installs or upgrades Pulumi automatically.

`testutil.Protocol` provides the complementary framework protocol server used
for precise unknown/secret/partial-state checks. Engine tests are build-tagged
`engine`; lint/vet explicitly include the engine and acceptance build tags
without executing any live tests.

### Bulk defaults and ambiguous server outcomes

`TestDefaultVariableEngineBulkHundredConverges` creates 100 independently owned
defaults at the provider's default five requests/second and five-request limit.
It exercises default batching and batch size 1, one successful apply, encrypted
checkpoints/outputs, read-only refresh, and mutation-free unchanged reapply.
Unmanaged tuples remain untouched. Write-count reduction is asserted without
assuming every run collects identical batches; one observed run used 7 shared
write requests rather than 100 individual writes.

`TestDefaultVariableEngineBulkAmbiguousOutcomes` applies changes before HTTP 500,
including a fixture-only partially visible batch. Confirmed tuples complete,
unconfirmed tuples retain IDs and encrypted `pendingValue`, and late visibility
repairs state without replay. This models possible outcomes, not a claim about
Convex's actual batch atomicity.

`TestDefaultVariableEnginePropagationRecoveryAcrossRestarts` distinguishes
uncertain rollout submission from accepted submission followed by failed reads.
Each CLI operation starts a fresh provider, proving checkpoint-based recovery.
It verifies explicit policy-disable acknowledgement before a deliberate new
submission, without assuming that an earlier rollout was canceled.

Fixture records include start/finish times and report peak handler overlap.
The bulk engine case checks the paced envelope and non-overlapping same-project
writes. Controlled-clock Management API tests use `RequestProbe` to measure exact
start spacing and open response bodies across 120 callers, including a canceled
queued caller that never reaches the transport. These are offline provider-limit
checks, not measurements of upstream quotas.

From `provider/`, run the focused offline cases with:

```sh
go test ./internal/management ./internal/resources ./internal/testutil
go test -tags=engine ./tests/engine -run 'TestDefaultVariableEngine(Bulk|PropagationRecovery)' -timeout=10m
```

`pnpm test:race` additionally requires CGO enabled and a Go-compatible C compiler
on PATH. A missing compiler is a verification blocker, not a passed race check.
No command above uses live Convex credentials or creates live infrastructure.
The [bulk verification map](bulk-verification.md) links all 33 delta scenarios
to concrete tests or reviewed contract evidence.

Credential engine cases cover all four families, generated/fixed-name ordering,
explicit expiration replacement, expired metadata-only import, unchanged
triggers, retained secret outputs, and encrypted checkpoint envelopes.
Ambiguous replacement fixtures simulate a create that took effect but returned
an unexpected failure: the old credential remains owned and encrypted, no
second create or guessed revocation occurs, and destroy only removes the old
verified identity. Uncorrelated fixture metadata is intentionally left alone,
not assigned a synthetic ID for silent cleanup.

Role engine cases verify paginated import/no-op convergence, stable-ID
permission updates, drift repair, and repair after accepted-but-unread updates
without replay. `CustomRoleInUse` remains a failure without membership mutation.
The generated-SDK role example has zero-write creation/import fixture previews.

Discovery protocol tests exercise every registered project/deployment GET,
exact query encoding (including repeated tags, false booleans and opaque
cursors), unsafe selector/page-size rejection, provider-instance isolation, and
contract/authorization failures without fabricated empty success. The
TypeScript discovery example runs all fourteen GETs with ordinary/Output
bindings and explicit provider routing in preview/apply/no-op/destroy, with
zero remote writes and exact large-ID output assertions.

Credential/configuration discovery adds eight contract-tested GETs and both
SDK forms through independent provider endpoints. Token-details engine cases
exercise team/project variants. Default values have nested protocol secret
markers and encrypted stack exports: the Output form preserves secrecy, while
plain Promise callers explicitly rewrap with `pulumi.secret` as demonstrated.
Incomplete default-variable pagination returns no partial values or fabricated
continuation controls.
Member/invitation/audit protocol tests cover PAT/team-token access failures,
exact audit filters, safe time-window boundaries, four actor variants, lossless
JSON metadata, and no membership/invitation writes. Their SDK forms are included
in the encrypted-export engine example.

`pnpm generate:queries:check` validates set equality between pinned GETs,
inventory mappings, and registered functions, verifies referenced test files and
test names exist, and checks deterministic generated API documentation.
`pnpm contract:check` includes that check. Negative fixtures demonstrate missing
GETs, unregistered or extra functions, missing evidence, and stale docs fail
without rewriting the checkout. This validates accounting, not live access.

Operation receipt tests build a separate private fixture plugin using the same
shared lifecycle controller, never adding a dummy resource to the public
provider/schema/SDK. They cover historical refresh/import rejection, mutation-free
preview, explicit key/argument replacement, no inverse deletion, and uncertain
create/replacement retries without another POST. The default harness still
builds the ordinary production plugin for all other suites.
Recovery-specific cases use that production plugin to verify scoped confirmation
reads, exact IDs/regional URLs, unchanged applies, historical refresh, explicit
replacement, window rejection, and retained infrastructure after receipt delete.
Accepted-but-unobserved recovery remains `submitted` without a second POST or
fabricated settings restoration.

Operation-family engine cases additionally cover membership email encryption,
accepted-invitation non-replay, permission retention, pending DNS validation,
short-lived token retention/explicit remint, and the generated public SDK
example for every family (including restricted team-creation rejection).

Live operation cases are opt-in only: `CONVEX_ACCEPTANCE_OPERATIONS=1` plus
ordinary/privileged acceptance gates. The implemented cases delete/recover only
run-owned journaled projects/deployments and request domain validation on a
run-owned target without DNS writes. They never retry an uncertain action.
Membership permission changes, accepted-invitation flows, local token minting
and restricted team creation have **offline coverage only**, not live evidence.
No live operation case has been run.

`pnpm test:cli` runs the pinned `convex@1.52.0` development-only compatibility
fixture. It loads the shipped bundle with main dispatch replaced by a test
adapter, retains real preflight/config code, and intercepts forbidden integration
and push boundaries. Both apply/dry-run and an unsafe raw-dry-run positive
control are checked. The additional unmodified CLI entrypoint runs full fixture
apply/dry-run paths for prod/dev/existing-preview/custom, including bundling,
typecheck and codegen; all sockets route to loopback and unexpected requests fail.
A real installed-pnpm workspace staging case runs the pinned CLI version command
and verifies copied dependency routing and checkout preservation. These are
offline compatibility results, not live evidence or a full deployment rehearsal.

Code engine cases cover staged create/source updates, unchanged applies,
credential/policy-only updates, explicit redeploy, generated-output non-loops,
saved-plan mismatch rejection, both preview modes and visible unknown-key skips.
Initial/update uncertainty remains checkpointed across refresh without same-intent
replay. Encrypted exports verify key secrecy; deleting the receipt leaves code
and infrastructure intact. The public SDK code example previews both policies.

`pnpm test:sdk` runs five Vitest consumer behavior tests with Pulumi mocks;
`pnpm typecheck` also compiles positive/negative API type fixtures. These check
bindings, provider/options routing, exact string IDs and secret behavior, not
native lifecycle correctness. Generated bindings are excluded from handwritten
runtime coverage. With no production TypeScript overlays, that gate explicitly
reports **NOT APPLICABLE**, not a claimed 100% pass; any future overlay must meet
all four 95% metrics and appear in the report.

`pnpm generate:check` compares all pinned generated artifacts without repairing
the checkout. `pnpm pack:check` compiles/packs the SDK and installs it with offline
pnpm in a temporary external consumer (paths include spaces), with lifecycle
scripts disabled. It verifies required/forbidden files, runtime imports, strict
declarations, version/plugin metadata and no application CLI dependency. It
does not establish uncached plugin acquisition from an authorized release host.
