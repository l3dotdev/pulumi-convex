# Run one deliberate action

Some actions aren't resources you can continuously reconcile. This example
selects **one** recovery, membership, domain-validation or local-token action
and keeps a record of its execution in Pulumi state.

It does not create a project/backend automatically, invite anyone by default,
or enable restricted team creation.

## Configure an action

Complete the [shared setup](../README.md#running-an-example). In this directory,
create a stack and configure an independent PAT:

```sh
pulumi stack init dev
pulumi config set teamId YOUR_TEAM_ID
pulumi config set --secret accessToken
pulumi config set action validate-domains
pulumi config set deploymentName YOUR_DEPLOYMENT_NAME
pulumi config set executionKey validation-1
pulumi preview
```

That preview plans a domain-validation request; applying sends it to Convex.
Use an existing target you are authorized to change.

| `action`                   | Additional settings                                                   |
| -------------------------- | --------------------------------------------------------------------- |
| `recover-project`          | `projectId`                                                           |
| `recover-deployment`       | `deploymentName`                                                      |
| `invite`                   | Secret `email`, `role`; `customRoles` when role is `custom`           |
| `cancel-invitation`        | Secret `email`                                                        |
| `change-member-role`       | `memberId`, and exactly one built-in `role` or nonempty `customRoles` |
| `validate-domains`         | `deploymentName`                                                      |
| `mint-local-ai-token`      | A verified local `deploymentName`                                     |
| `restricted-team-creation` | Schema example only; execution is disabled                            |

Team creation's schema requires `teamName`, `defaultRegion` and
`acknowledgeRestrictedAccess: true`, but acknowledgment never unlocks execution.

## The execution key is your intent to run

Keep `executionKey` stable between runs. Changing it **or an action argument**
requests another execution. Don't generate a timestamp or random key on every
program evaluation.

Unchanged applies and refresh don't repeat the action, even after an invitation
is accepted or a short-lived token expires. The AI token is secret and
short-lived; it isn't a continuously renewed integration credential.

## Deleting the record does not undo the action

Recovered resources stay recovered, invitations aren't canceled, permissions
aren't rolled back and tokens aren't revoked merely because you delete a record.
Protection is enabled by default; review before allowing replacement/deletion.

`submitted` means the API accepted the request, not that all asynchronous work
has finished. After an uncertain failure, inspect the target before deliberately
requesting another execution. Lost state can lose the execution record; there is
no exactly-once guarantee or supported receipt import.

See [operation records](../../docs/operation-receipts.md),
[recovery limits](../../docs/recovery.md) and
[membership safety](../../docs/membership-operations.md).
This exact example has offline engine coverage; its actions have not been
live-run as a suite.
