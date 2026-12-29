# A protected role definition, not member assignment

This program uses the generated public SDK and an independent bootstrap PAT to
define a protected custom role. Its two ordered statements allow project/
deployment metadata reads and explicitly deny deployment data writes for an
**explicitly configured** resource selector. It never expands that selector,
uses implicit wildcard actions, or assigns/invites/detaches members.

From the repository root run `pnpm install --frozen-lockfile` and `pnpm build`.
Install the matching native candidate plugin explicitly until release packaging
is ready. Select a stack here and set:

```sh
pulumi config set --secret accessToken
pulumi config set teamId <intended-team-id>
pulumi config set resource project:slug=my-app
pulumi preview
```

No live apply is part of ordinary verification. API authorization and
entitlements are authoritative; failures do not trigger fallback identities or
privilege escalation. Protection defaults to true.

Changing role statements can affect members who already have the role, even
though this program does not manage their assignments. Review permission edits
carefully. Name/description/statement updates keep the same ID; team changes
replace the role. Description omission remains unmanaged.

## Import and deletion

Set `roleImportId` to `v1/custom-role/<team-id>/<role-id>` and `roleName` to the
existing name. The existing statements, exact resource selector, and any
managed description must match this program for import to converge. Remove
import configuration after success, and verify a no-change preview. Do not
import a shared privileged role into a disposable test stack.

Refresh/import follow supported cursor pages and retain explicit allow/deny,
action-list/wildcard, and resource meaning. Empty action lists are never
promoted to wildcards. This example does not use `allActions: true`; it would
be an explicit broader-permission request, not shorthand for missing actions.

An in-use role cannot be deleted merely by removing its definition from this
stack. Change member assignments explicitly and review protection before an
authorized deletion. The provider preserves `CustomRoleInUse`; it never
silently detaches members, rolls back permissions, or escalates access.

The exact program compiles and previews against local fixtures in creation
and import modes with zero writes. See [role semantics](../../docs/custom-roles.md)
and [acceptance safeguards](../../docs/acceptance.md). Live role acceptance
requires separate privileged and role-specific opt-ins and has not been run.
