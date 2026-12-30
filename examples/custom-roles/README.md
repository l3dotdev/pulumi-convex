# Define a custom role

This example defines a protected role that allows project/deployment metadata
reads and denies deployment data writes for a resource selector you choose.

It **does not assign the role to anyone**, invite members or change existing
assignments. Your account still needs the required Convex permissions and plan.

## Try it

Complete the [shared setup](../README.md#running-an-example), then run from this
directory:

```sh
pulumi stack init dev
pulumi config set teamId YOUR_TEAM_ID
pulumi config set --secret accessToken
pulumi config set resource project:slug=my-app
pulumi preview
```

Use an independent bootstrap PAT. Review the exact `resource` selector and both
permission statements before applying. Optional settings are `roleName`,
`description` and `protect` (true by default).

## Updating and deleting roles

Name, description and statement changes update the same role. Changing the team
replaces it. Omitting the description leaves it unmanaged.

Permission changes can affect anyone already assigned to the role, even though
this program doesn't manage their assignments. Empty action lists are never
interpreted as wildcards.

If Convex reports that a role is in use, deletion fails. The provider won't
detach members, escalate access or roll back their permissions automatically.

## Import an existing role

Set `roleImportId` to `v1/custom-role/<team-id>/<role-id>` and `roleName` to the
existing name. The selector, statements and any managed description must match
the existing role. Remove the import setting afterward and check for a
no-change preview.

Don't import shared privileged roles into disposable test stacks.
See [role semantics](../../docs/custom-roles.md) for the full permission and
ownership rules. This example has offline creation/import preview coverage;
live role acceptance has not been run.
