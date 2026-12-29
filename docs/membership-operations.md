# Invitation and member-role operations

`operations.TeamInvitation`, `operations.TeamInvitationCancellation`, and
`operations.TeamMemberRoleChange` are historical receipts, not continuously
reconciled invitations or permissions.

They require `credentialContext: personalAccessToken` and a separately managed
PAT. OAuth, team/project tokens and unknown contexts fail before any request.
The declaration is not proof of server authorization; API permission errors
remain errors. Only the selected provider's credential is used.

## Exact roles and identities

- Invitations require `role: admin | developer | custom`.
- Admin/developer invitations **omit** `customRoles`, including empty lists.
- Custom invitations require a nonempty `customRoles` list.
- Member changes require **exactly one** built-in `role: admin | developer`
  or a nonempty `customRoles` list. The literal role `custom` is not accepted
  by that endpoint; the list assigns the custom state.
- IDs are canonical nonnegative decimal int64 **strings**, including `0`.
  Lists retain order and never expand to wildcard permissions. Duplicate,
  empty, noncanonical and overflowing role IDs are rejected.
- Email selectors require an exact address without display name or whitespace
  padding. They are secret inputs/outputs, including refresh and encrypted
  engine checkpoints.

Each real create submits one pinned POST without mutation retry or invented
parameters. There is no hidden member/role creation. The API decides whether an
invitation is pending, accepted or forbidden. Cancellation of an accepted
invitation is **not** member removal; rejection never tries another endpoint.

## History is not ongoing permission ownership

API acceptance produces `submitted`, not proof of invitation acceptance or a
verified permission snapshot. Use separate discovery functions for current
membership and pending invitations; those reads do not drive receipt drift.

After an invitation is accepted externally, no-op apply and refresh do **not**
reinvite. External permission changes do not trigger role enforcement. Deleting
receipts does not cancel/reinvite, remove members, or restore old permissions.
To deliberately act again, inspect remote state and change an action argument
or `executionKey`.

Ambiguous failures preserve `uncertain` evidence without replay, including after
refresh. Receipt loss, forced replacement or changed intent can lose that
evidence: this is not exactly-once delivery. Import/static lookup unsupported.
See [shared semantics](operation-receipts.md).

Protocol fixtures cover exact bodies, role exclusivity, PAT restrictions,
unknown previews, secrets and denied/ambiguous failures. Production-plugin
engine fixtures cover accepted-invitation non-replay, encrypted emails, explicit
replacement and no permission rollback on deletion. No live membership action
has been executed.
