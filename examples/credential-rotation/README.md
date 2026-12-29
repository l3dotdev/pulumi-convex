# Credential ownership, rotation, and metadata-only import

This generated-SDK example uses an **independently managed bootstrap PAT** from
secret configuration. It never configures a provider with one of its disposable
child tokens. It creates protected infrastructure and deployment/preview keys;
account/team tokens require additional `createPersonalToken` /
`createTeamToken` configuration, both false by default.

## Setup and costs

From the repository root run `pnpm install --frozen-lockfile` and `pnpm build`.
Install the matching native candidate plugin explicitly until release packaging
is available. In this directory select a stack, then set:

```sh
pulumi config set --secret accessToken
pulumi config set teamId <dedicated-team-id>
pulumi config set expiresAt <future-integer-milliseconds>
pulumi preview
```

Choose an explicit expiration at least 30 minutes in the future. Do not compute
it from the current clock on every run: that would continually replace keys.
Only a separately reviewed live apply creates billable backend infrastructure
and credentials. PAT scope can exceed the selected team; use a dedicated
disposable account when exercising that option.

Alternatively supply **both** `projectId` and `deploymentName` to use an existing
explicit scope without adopting/deleting that infrastructure. Check that the
backend belongs to the intended project/team. No application CLI is installed
or run, and no code is deployed.

## Rotation and protection

Names are omitted by default, so each real replacement receives a new unique
name. Changing `rotationTrigger` intentionally requests replacement; leaving it
unchanged does not mint another credential. Review `pulumi preview` first.
Protection defaults to true: deliberately unprotect the disposable resources
before an authorized rotation or destruction.

Consumers must depend on the new secret output before old-key deletion when
coordinating client handover. This example exports only IDs, never keys/tokens;
it does not claim transactional client switchover or rollback.

Explicit names (`deployKeyName`, `previewKeyName`, `personalTokenName`,
`teamTokenName`) are optional. Reusing the same fixed name in the same scope
requires delete-before-create, with a possible outage. New conflicting names
fail rather than take over another credential.

## Why OAuth is not substituted

Managed deploy/preview keys reject OAuth and unknown credential contexts:
Convex can reuse an OAuth grant instead of creating an independently revocable
child. A team/project token-details variant alone cannot prove independence.
This example deliberately uses PAT context and never logs in or falls back to
another credential.

Personal token creation requires PAT. Team token creation supports PAT or
verified OAuth team context, **not** an ordinary team token. Changing this
example's context to OAuth would still make its deploy-key resources unsafe and
rejected.

## Metadata-only import

Set the matching `<prefix>ImportId` and `<prefix>Name` for any credential:

| Prefix          | Import identity                                |
| --------------- | ---------------------------------------------- |
| `deployKey`     | `v1/deploy-key/<deployment>/<metadata-id>`     |
| `previewKey`    | `v1/preview-key/<project-id>/<metadata-id>`    |
| `personalToken` | Decimal metadata ID for the authenticated user |
| `teamToken`     | `v1/team-token/<team-id>/<metadata-id>`        |

For imported keys, supply existing `projectId` / `deploymentName`. All managed
arguments must match: the deployment key needs exactly `deployment:deploy`,
and `expiresAt` must match the current expiration. Enable the corresponding
token option if importing a personal/team token. Remove import configuration
after successful import, and verify no-change convergence before rotation.
Leave `rotationTrigger` unset during the initial metadata import; a new trigger
requests a new credential rather than reconstructing historical rotation intent.

Import cannot recover the one-time secret. Its output remains absent rather
than a usable placeholder, and import/refresh never silently rotate it.
Member/user-scoped missing metadata is not global absence. Deletion of an
import without a stored secret requires a uniquely verified current name;
duplicate/invisible names cause safe refusal.

An ambiguous creation can leave an uncorrelated remote credential. Inspect the
scope and issued metadata before intentionally retrying; do not guess cleanup
selectors. See [credential ownership](../../docs/credential-ownership.md),
[managed keys](../../docs/deploy-keys.md), and
[access tokens](../../docs/access-tokens.md).

The exact program is compiled and fixture-previewed offline in creation and
metadata-import modes. These checks are not live acceptance or release evidence.
