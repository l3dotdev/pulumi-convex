# Personal and team access tokens

## Personal tokens

`PersonalAccessToken` owns a newly created PAT for the authenticated user.
It requires an explicitly declared `personalAccessToken` provider
`credentialContext` and a separately managed bootstrap PAT. OAuth, team/project
tokens, and unknown contexts fail before real resource API calls; the provider
does not switch identities or probe token details to guess a PAT.

The resource has unit/protocol coverage, generated TypeScript bindings, and
engine lifecycle/expiration/rotation/import and ambiguous-failure tests.
Separately authorized live acceptance cases are present but not run. This is not
release-ready or live-verification evidence.

## Inputs and secrets

- Optional `name` selects a unique public metadata name. Omission generates a
  fresh random name only during real creation.
- Optional `expiration` uses `{ mode: "at", at: <integer milliseconds> }` or
  `{ mode: "never" }`. Omission uses the API default. Convex enforces the
  requirement of at least 30 minutes in the future at creation.
- Optional `rotationTrigger` requests replacement when changed.

`accessToken` is a one-time secret output retained for the exact recorded
identity across refresh. It is **absent** after metadata-only import.
`metadataId`, `observedName`, `creationTime`, `expiresAt`, `lastUsedTime`, and
`ssoTeamId` are API metadata. Usage changes do not rotate or renew a token.

Immutable changes replace the credential. Unique/generated names allow
create-before-delete. Reusing a fixed name in the same authenticated-user scope
requires destructive ordering and can interrupt clients; review the plan and
protect valuable credentials. Never use the disposable child as the provider's
bootstrap credential.

## Import and visibility

Import with the canonical decimal **token metadata ID**, not a PAT secret or
name. The current authenticated user's paginated listing must identify it.
All pages are examined before proving name uniqueness or correlation.

A successful listing that lacks the ID is not proof of global deletion.
Refresh reports the visibility problem instead of discarding state or
replacing an invisible token. Forbidden/incomplete/failed listings remain
errors; no same-named visible credential is adopted.

Metadata-only import succeeds without recovering the secret. It neither mints
a replacement nor fails solely because the original secret is unavailable.
An expired token is not silently renewed.

## Safe deletion and uncertain creation

Deletion uses the stored identity-bound secret when available. Otherwise, the
exact metadata ID must resolve to a unique **current** name across all visible
pages. Duplicate or invisible names fail safely; the listed numeric ID is
never blindly submitted as a delete selector.

An already-absent owned credential can be targeted precisely by its retained
secret, and the endpoint's confirmed missing result is idempotent. A
metadata-only import that is no longer visible cannot prove absence and
requires operator remediation rather than guessed deletion.

Identifiable active-provider secrets are protected from revocation. This does
not establish all external aliases or recover missing imported secrets.
Use an independent bootstrap credential and an encrypted, access-controlled
state backend.

An accepted creation followed by an ambiguous/failed correlation read is not
replayed. Inspect the user's token metadata and import verified identity before
intentionally retrying. Known metadata identity is retained as partial state
when a response secret or timestamp is unusable; no usable placeholder is
fabricated.

## Team tokens

`TeamAccessToken` uses `teamId` (or the provider's convenience default) plus the
same optional name, expiration, and rotation inputs. Creation decodes the
declared HTTP **201** body, extracts `accessToken`, and correlates it to exactly
one fresh token metadata ID across all member-visible pages.

Its secret output is also named `accessToken`. It exposes `creatorId` rather
than the personal token's `ssoTeamId`; usage metadata is read-only.
Import uses `v1/team-token/<team-id>/<token-metadata-id>`, never a secret.
Metadata-only import, duplicate-name refusal, member-visibility safeguards,
one-time secret retention, and uncertain-create rules are the same as above.

Creation accepts explicitly declared PAT or OAuth context. An **ordinary team
token cannot create another team token** under the pinned contract. Unknown
and project-token contexts are rejected without fallback. An OAuth declaration
alone cannot distinguish team from project grants, so real OAuth creation first
reads the supported token-details endpoint and requires the authoritative team
variant to match the desired team. Check/preview/configuration do not perform
that probe, and a team/project detail variant is never used to assume
independently owned deploy-key behavior.

Metadata reads/deletion can additionally use an ordinary team-token context.
Before deletion using team/OAuth credentials, the provider resolves active team
token identity through token details and rejects revoking that ID—even for an
import without its secret. PAT-based deletion does not require a token-details
variant; any held target secret is still compared with the bootstrap PAT.
Forbidden, wrong-team, or unrecognized detail responses fail safely before
revocation.

Both token resources have unit/protocol and engine coverage.
Engine tests verify zero-write previews, encrypted secret outputs, secret
retention on refresh, unchanged-trigger no-ops, explicit expiration replacement,
create-before-delete with generated names, delete-before-create with fixed
names, expired metadata-only import without renewal, and destroy.
Ambiguous replacement cases retain the old encrypted credential, submit no
second create or guessed revocation, and leave uncorrelated remote fixture
metadata for explicit remediation. The separately gated live cases have not
been run; see [acceptance safeguards](acceptance.md).

See [shared ownership safeguards](credential-ownership.md) and
[import grammar](import-identities.md).
