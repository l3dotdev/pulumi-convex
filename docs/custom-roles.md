# Custom roles

`CustomRole` reconciles one team's role definition. It does **not** assign,
detach, invite, or remove members. API permissions and entitlements remain
authoritative; the provider never changes its identity or escalates access after
a denied request.

Creation decodes the pinned HTTP **201** role response. Name, description, and
statements update in place with the same scoped ID; changing `teamId` requires
replacement, not a transfer. IDs and creator/team metadata are decimal int64
strings, including `0`, without JavaScript number conversions.

## Permission inputs

Each ordered statement has:

- `effect`: explicit `allow` or `deny`.
- `resource`: the exact API selector, such as `project:slug=my-app` or
  `project:*:deployment:type=prod`. No trimming or wildcard expansion occurs.
- Either `actions`: an array of exact pinned actions, or `allActions: true`:
  an explicit request for the API wildcard string `"*"`.

Both selectors together are invalid. `actions: ["*"]` and invented action names
are rejected rather than promoted to wildcard access. An explicit empty actions
array remains `[]`, not a wildcard or null. An empty `statements` array removes
all rules. Action order/duplicates normalize as a set; statement order, effects,
and selectors are retained.

`teamId` may use the provider's convenience default. Description omission is
unmanaged/preserve; an explicit empty string clears its text. Required full
updates first read current metadata so an omitted description is preserved.
Null and empty API description text compare equivalently to avoid oscillation.
This is not a transaction against concurrent external role edits.

## Import, refresh, and failure safety

Import using `v1/custom-role/<team-id>/<role-id>`. Reads exhaust the supported
cursor pages, reject repeated/incomplete pagination, and verify exact team/role
identity before reconstructing inputs. Incomplete/forbidden reads are errors,
not missing roles. A complete successful listing without the ID removes
refreshed state.

Preview/Check/Diff never mutate roles or memberships. Unknown statement/scope
inputs remain unknown; an unknown action list is never replaced with wildcard
permissions.

Known identities survive partial metadata decoding and uncertain updates.
Reconciliation reads current metadata before deciding whether another update is
necessary, so an accepted update is not blindly replayed. Unexpected creation
responses can still require manual inspection; no synthetic role ID or
automatic second create is returned.

Deletion uses the documented numeric role ID in its recorded team scope.
`CustomRoleInUse` is preserved with guidance to change assignments **explicitly**
before retrying. There is no automatic member detach/reassignment, permission
rollback, or replacement fallback after rejection.

The resource has unit/protocol fixtures, generated bindings, and real-engine
create/no-op/update/drift/refresh/import/destroy coverage. Engine cases include
accepted-but-unread updates and in-use deletion failures without membership
calls. The [example](../examples/custom-roles/README.md) compiles and previews
against fixtures in creation/import modes with zero writes.

The live acceptance case additionally requires privileged and role-specific
opt-ins, creates only a new unassigned run-owned role, and journals known IDs
immediately for bounded cleanup. It never changes a member assignment, including
on cleanup failure. It has not been live-run; these checks are not release
readiness or comprehensive permission/entitlement verification.
