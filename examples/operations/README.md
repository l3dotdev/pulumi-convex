# Explicit operation receipts

This program executes **one** explicitly selected action. It does not create a
project/deployment implicitly, invite anyone by default, or enable restricted
team creation.

After building/linking the workspace SDK and installing the local plugin, set
`accessToken` with `pulumi config set --secret`, `teamId`, `action`, and a reviewed
non-secret `executionKey`. IDs must be canonical decimal **strings**.

| `action`                   | Additional configuration                                                                 |
| -------------------------- | ---------------------------------------------------------------------------------------- |
| `recover-project`          | `projectId`                                                                              |
| `recover-deployment`       | `deploymentName`                                                                         |
| `invite`                   | secret `email`, `role`; `customRoles` only for `custom`                                  |
| `cancel-invitation`        | secret `email`                                                                           |
| `change-member-role`       | `memberId`, exactly one built-in `role` or nonempty `customRoles`                        |
| `validate-domains`         | `deploymentName`                                                                         |
| `mint-local-ai-token`      | verified local `deploymentName`                                                          |
| `restricted-team-creation` | `teamName`, `defaultRegion`, `acknowledgeRestrictedAccess: true`; **execution disabled** |

Membership requires the declared PAT context. This example selects it explicitly.
Provider permissions remain authoritative. Do not use production membership
targets for experiments.

Protection defaults true. Set `protect: false` only after review if you want
receipt deletion/replacement. Deleting a receipt is **not an undo**: recovered
infrastructure remains, accepted invitations stay accepted, permissions are not
rolled back, domains stay attached, and tokens are not revoked.

Changing the execution key **or any action argument** deliberately runs again.
Do not use timestamps or random keys generated on every program evaluation.
No-op apply and refresh never resend the action, even after invitation acceptance
or token expiry. The AI token is short-lived and secret, not a permanent integration
credential; intentionally change the key only after inspecting the target.

`submitted` means API acceptance, not convergence. Ambiguous failure retains an
`uncertain` receipt; inspect remote state before requesting a new execution.
Receipt loss, forced replacement or state edits can lose that evidence, so no
exactly-once guarantee is claimed. Import and generated static lookup helpers
cannot reconstruct historical receipts.

See [operation semantics](../../docs/operation-receipts.md),
[recovery limits](../../docs/recovery.md),
[membership safety](../../docs/membership-operations.md), and
[restricted team creation](../../docs/restricted-team-creation.md).

No live action has been run to validate this example. Engine smoke tests use
the local fixture API and production provider.
