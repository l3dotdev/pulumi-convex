# Credential ownership safeguards

The shared implementation in `provider/internal/credentials/` is offline-tested.
All four credential resources use these safeguards and have unit/protocol and
engine lifecycle/expiration/rotation/import coverage. Engine cases also verify
encrypted checkpoints and ambiguous replacement failures without replay or
guessed cleanup. Credential acceptance cases are separately gated and have not
been live-run. See
[managed keys](deploy-keys.md) and [access tokens](access-tokens.md); offline
fixtures alone do not establish release readiness or live verification.

## Correlation and names

State identities contain only canonical metadata IDs and their deployment,
project, or team scope. Personal token IDs are scoped implicitly to the
authenticated user. IDs never contain credential values.

Each actual create can allocate a fresh random default name from the public
logical resource name. Names are not generated from secrets. Before creation,
the visible listing must show that the selected name is unused. After an
accepted creation, exactly one new metadata ID must correlate to that name in
the same scope. Ambiguous, incomplete, or failed reads are not permission to
mint again, adopt a pre-existing token, or revoke a guessed credential.

Deploy-key listings use their complete array response. Preview-key snapshots
explicitly include managed keys. Personal/team token snapshots exhaust declared
cursor pages, including empty pages, with bounded traversal and repeated-cursor
protection. Finding one name on the first page does not prove uniqueness.

Name checks are not server-side reservations: other clients can race creation
or rename credentials. No exactly-once creation or cross-client transaction is
promised.

## Refresh, import, and deletion

A one-time secret remains bound to the exact verified identity recorded at
creation. Metadata refresh can preserve that prior secret; a metadata-only
import has no usable secret output. It never gets a placeholder credential or
silently rotates to obtain one.

The documented delete endpoints accept a secret or a unique name, not an
arbitrary listed metadata ID. Deletion prefers a retained, identity-bound
secret. Without it, the exact metadata ID must resolve to a usable current name
that is unique across the complete visible listing. Duplicate names cause a
safe refusal, not a guessed revocation.

Personal/team listings are authenticated-user/member scoped. Failure to find an
imported identity does not prove global absence; do not delete a same-named
visible token instead. A previously correlated held secret can supply an exact
deletion selector without claiming global absence. Access failures and
incomplete responses remain errors.

## Bootstrap credential protection

Use an **independently managed bootstrap credential**, never a disposable child
credential, to authenticate the provider. Before revocation, guards compare
known target material (including recognized deployment-key routing aliases)
and any verified active-token identity against the configured provider token.
Identifiable self-revocation is rejected.

This cannot prove every external alias or recover unavailable imported
secrets. A credential-context declaration is not proof of authorization, and a
`teamToken`/`projectToken` token-details variant does not establish OAuth
independence. The provider must not add a mandatory token-details discovery
request during configuration or use token parsing as proof of remote privilege.
Operation-specific team-token probes verify OAuth team scope before creation
and establish active team-token identity before deletion with team/OAuth
credentials. PAT operations do not assume a universal token-details variant.

Helper tests cover duplicate names across pages, scoped visibility,
metadata-only imports, prior-secret retention, self-revocation, and secret-safe
errors/debug formatting. They never call a live Convex endpoint.

The [credential rotation example](../examples/credential-rotation/README.md)
always uses an externally supplied bootstrap PAT, defaults to generated child
names and protected resources, and explicitly documents OAuth restrictions.
Broader account/team token creation is opt-in. Its exact public-SDK program is
fixture-previewed in creation and metadata-only import modes.
