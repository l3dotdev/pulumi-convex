# Explicit operation receipts

Management actions are distinct from reconciled resources and read-only
functions. An operation records a historical action, not continuously managed
infrastructure. The shared lifecycle is exercised through a **test-only plugin**;
the public [recovery](recovery.md), [membership](membership-operations.md), and
[deployment actions](deployment-operations.md) also use it.
[Team creation](restricted-team-creation.md) remains guarded/restricted.
There is no published
generic HTTP action, callback, URL, or method input.

## Intent and lifecycle

- Every concrete operation requires an explicit `executionKey`, a non-secret
  intent label, not an authentication token or server idempotency key.
- All action arguments and the execution key require receipt replacement when
  changed. Create-before-delete retains the old receipt if the new execution
  fails; deleting the old receipt performs no inverse action.
- Check and Diff never submit actions. Genuine create previews return planned
  inputs without allocating successful execution evidence or using old values
  for unresolved prerequisites.
- Real create validates known desired inputs, allocates a random local receipt
  ID, and submits its fixed catalogued mutation once. The Management client
  never automatically replays it, including after a 5xx or transport failure.
- Unchanged apply, refresh, and same-intent Update never resubmit an action.
  Changing arguments or `executionKey` deliberately requests a new execution.
  A forced replacement or recreation after losing state can also execute again.
- Read preserves the existing historical receipt and its input/secret shapes.
  A later missing invitation, restored project, expired token, or changed
  membership does not turn an old receipt into a request to run again.
- Delete forgets only local receipt state. It does not cancel invitations,
  delete recovered infrastructure, revoke minted credentials, or restore
  previous member permissions.
- Import is rejected with guidance. No remote receipt service can reconstruct
  original intent, secret outputs, or the historical outcome.

The receipt ID uses random bytes, not an execution-key, target, or secret-derived
hash. Local timestamps describe provider execution, not a remote transaction.
Historical inputs and secret outputs remain subject to the stack backend's
encryption/access policy.

## Honest outcomes and failure handling

| Outcome     | Meaning                                                                    |
| ----------- | -------------------------------------------------------------------------- |
| `submitted` | The API accepted the action; asynchronous completion is not promised.      |
| `succeeded` | The concrete operation explicitly confirmed its defined success condition. |
| `uncertain` | A submitted action might have taken effect but could not be confirmed.     |

A known rejected request returns an error without inventing an accepted receipt.
An ambiguous mutation failure retains its local identity, inputs and uncertain
outcome using partial initialization state. Raw response/callback messages,
URLs, input labels, and credentials are not forwarded in diagnostics.

An unchanged uncertain receipt remains an actionable error on apply, even if
refresh clears the engine's initialization errors. Its output-only uncertainty
diff routes to a non-executing Update that reports inspection guidance.
**Neither refresh nor retry resubmits the uncertain action.**

Inspect remote state before deliberately changing intent. Removing an uncertain
receipt only discards evidence; it does not roll back a possibly accepted
effect. A new execution key is not proof that replay is safe.

If the API accepted an action but optional follow-up observation failed, partial
state retains `submitted` rather than claiming confirmed success. Same-intent
reconciliation may retain that acknowledged receipt without repeating the
action; it never fabricates asynchronous convergence or successful observation.

There is **no exactly-once remote guarantee**. A provider/engine crash before a
checkpoint can lose the receipt despite remote success. State deletion, manual
taint/replacement, another stack, or external automation can intentionally or
accidentally submit the same remote action again. Coordinate owners and inspect
state before recovery or a new execution.

## Verification and implementation boundary

Protocol tests cover intent validation, unknowns and secret metadata,
replace-on-intent diffs, mutation-free previews, import rejection, preserved
history, local deletion, accepted-but-unobserved results, and uncertain partial
state without replay.

The private fixture plugin runs the same shared controller through actual
Pulumi engine create/no-op/refresh/replacement/destroy/import cases. Ambiguous
initial creates **and** replacements are retried and refreshed without another
POST. A new explicit intent gets a new receipt. The synthetic fixture resource
is absent from the production schema and generated SDK.

Concrete families embed the controller by value (the pinned inference
annotator traverses zero-valued resource structs), validate their own action
arguments, use the typed fixed submission helper, and explicitly classify
secret outputs. Follow-up observation uses only supported read operations.
The shared controller guards against a second mutation in one receipt; it
does not grant permissions or supply fallback credentials.

These are offline fixtures, not live operation authorization or release
readiness. Restricted team-creation execution and separately authorized live
operation acceptance remain unverified. Public operation-family engine tests
use the ordinary production plugin, not the synthetic fixture.
