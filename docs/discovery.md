# Read-only discovery

The [generated query API reference](queries.generated.md) joins every pinned
GET with its registered schema, credential alternatives, restrictions, sensitive
output paths, nested types, and offline evidence. `pnpm contract:check` and
`pnpm generate:queries:check` reject unmapped/unregistered reads, missing test
references, and stale generated documentation without rewriting it.

The first discovery group exposes fourteen generated TypeScript functions:

| Function                     | Scope and result                                                                |
| ---------------------------- | ------------------------------------------------------------------------------- |
| `getProject`                 | Exact canonical decimal project ID                                              |
| `getProjectBySlug`           | Explicit team ID/slug and project slug                                          |
| `listProjects`               | Team cursor page; `query` → `q`, repeated `tags` → `tag` with any-tag semantics |
| `listProjectTags`            | Team cursor page of tag names                                                   |
| `listDeletedProjects`        | Team cursor page with deletion/recovery deadlines                               |
| `getDeployment`              | Stable deployment name                                                          |
| `getProjectDeployment`       | Project ID and one active deployment selector                                   |
| `getProjectDeploymentBySlug` | Team ID/slug, project slug, and one active deployment selector                  |
| `listProjectDeployments`     | Project array; optional local/default/type filters, no pagination controls      |
| `listTeamDeployments`        | Team cursor page; sort, search, type, project, creator and default filters      |
| `listLocalDeployments`       | Visible team local-deployment array; no pagination controls                     |
| `listDeletedDeployments`     | Project cursor page with recovery deadlines/reasons                             |
| `listDeploymentClasses`      | Team class availability; no pagination controls                                 |
| `listDeploymentRegions`      | Team region availability/display names; no pagination controls                  |

Every function also has its generated `...Output` form for dependency-aware
inputs. Use `{ provider }` on both ordinary and output calls, as in the
[runnable example](../examples/discovery/README.md). Each provider instance has
its own credentials, endpoint, and team convenience default. An explicit team
input wins. Slug routes require explicit path selectors, not hidden ID lookups.

Calls perform only their catalogued GET. They never create infrastructure,
mint credentials, recover deleted objects, or alter memberships. Known-input
preview **may perform reads**, unlike resource mutation previews. Unknown
configuration/selectors do not trigger fallback credentials or zero-ID queries;
output forms await dependencies, while direct unresolved invokes are rejected.

## Selectors and result fidelity

Deployment-in-project lookups require exactly one active selector:
`reference`, `defaultProd: true`, or `defaultDev: true`. False booleans are
preserved as query values but do not select a default. Default development
selection and some local visibility are specific to the calling member.

Public numeric identities are canonical nonnegative decimal int64 strings,
including `0`. No ID is converted through a JavaScript number. Timestamps are
numbers only within JavaScript's exact-integer range; unsafe values fail.

Deployment results contain `kind: "cloud" | "local"` with exactly one
corresponding `cloud` or `local` payload. Cloud metadata includes the
authoritative API URL, ID, region, reference, class, default status, optional
timestamps and boolean overrides. Local metadata retains port, device name and
activity; it never gains an invented cloud URL/ID. Both retain project/creator
identities and available preview metadata. Null/absent optional values become
absent optional outputs without replacing false with a default.

## Pages and failures

Supported cursor functions return one page with `items` and `pagination`.
`limit` must be an integer from 1 through 100. Omission uses the API default.
Continue explicitly with `nextCursor` using the same endpoint, scope and
filters. No cross-page snapshot guarantee is implied. `hasMore` without a
usable advancing cursor fails safely rather than fabricating completeness.
Nonpaginated endpoints have no invented cursor or page-size inputs.

Forbidden, missing, transient and invalid-response failures remain errors,
not fabricated empty lists or absent-object success. Individually catalogued
GETs use the selected provider's bounded retry policy. Diagnostics omit raw
query values, cursors, response messages and bearer tokens.

Authorization/entitlements remain API-authoritative; public discovery does not
imply every credential can read every route. The pinned contract records the
allowed security schemes per operation. These fourteen routes have offline
protocol contract/error/selector tests and an exact-SDK engine example;
live verification has not been run. The package is not release-ready.

## Credential and configuration queries

Eight more functions have generated ordinary and Output forms:

| Function                          | Scope and result                                                                             |
| --------------------------------- | -------------------------------------------------------------------------------------------- |
| `listDeployKeys`                  | Deployment metadata array; no key secrets or page controls                                   |
| `listPreviewDeployKeys`           | Project metadata array with optional `includeManaged`; no page controls                      |
| `listPersonalAccessTokens`        | Authenticated user's PAT metadata cursor page; PAT-only API                                  |
| `listTeamAccessTokens`            | Authenticated member's team-token metadata cursor page                                       |
| `getTokenDetails`                 | Selected provider's declared team/project-token metadata variant                             |
| `listCustomDomains`               | Deployment attachments with pending/verified metadata; no page controls or revalidation      |
| `listDefaultEnvironmentVariables` | Project defaults with exact-name/type filters; secret values and coalesced type associations |
| `listCustomRoles`                 | Team role cursor page; exact ordered permission meaning, no assignments                      |

These calls never mint, revoke, rotate, recover, or reconstruct usable token
secrets. Metadata IDs are not assumed deletion selectors. Member/user-scoped
empty pages do not establish global credential absence or ownership.
`managedBy` key metadata preserves Vercel, agent, and OAuth-app variants.
Token details preserve `type` and exactly one of `teamId`/`projectId`, not a
claim of PAT support, credential origin, or independently owned OAuth tokens.

The pinned API permits PAT access for personal-token listings, PAT/team-token
access for custom roles, and PAT/OAuth-team/team-token access for team-token
metadata. Other routes' schemes remain in the pinned operation inventory.
Local credential-context declarations are not proof of authorization; rejected
reads fail without fallback identity, hidden token-detail probes, or fabricated
empty results.

Default variables are future-deployment defaults, not running deployment
variables. Values are secret in the schema and provider protocol, including
nested list entries. **Use the Output form to preserve secrecy automatically.**
The standard Pulumi JavaScript runtime unwraps secret markers for plain Promise
invokes. If using that form, explicitly wrap the Promise with `pulumi.secret`
before consuming/exporting it. Never log an unwrapped value. The
[configuration discovery example](../examples/configuration-discovery/README.md)
demonstrates both safe forms and independent provider routing.

Default-variable listing has no verified cursor/limit request controls.
Unexpected `hasMore: true` fails safely without returning partial values or
inventing continuation parameters. Role and token cursor queries still return
one supported page. Domain reads never invoke verification or manage DNS.

All eight routes have protocol contract/error/secret/variant tests and
public-SDK engine coverage for both ordinary/Output forms, two independent
providers, both token-detail variants, and encrypted default-value exports.
Live verification remains not run.

## Team, invitation, and audit queries

`listTeamMembers` and `listPendingTeamInvites` are PAT-only reads without page
controls. They preserve built-in/custom role metadata and exact attached-role
IDs. Members also retain directory management/synchronization flags, including
explicit false values. Invitation expiration is authoritative metadata, not a
request to resend/cancel an invitation. No member or role assignment is changed.

`listAuditLogEvents` permits PAT/team-token access in the pinned contract. It
requires explicit safe-integer millisecond `from`/`to` values with `from <= to`,
and exposes supported `memberId`, exact `action`, `cursor` and integer `limit`
filters. No implicit wall-clock window is used. System/member/token/integration
actors are distinguished; token ID `0` remains the documented legacy actor
identifier, not an absent value.

Audit `metadataJson` is compact JSON **text**, preserving arbitrary payloads,
JSON null, and number lexemes without passing metadata IDs through float64.
Metadata, client IP/user agent, and member/invitation emails are classified as
secret outputs. Output queries propagate that classification; ordinary Promise
results must be explicitly rewrapped with `pulumi.secret` before use/export.
The configuration-discovery example demonstrates both forms and encrypted
exports for all sensitive query families.

One pinned upstream discrepancy remains explicit: audit request actions include
`deployment:backups:configurePeriodic` and `deployment:backups:disablePeriodic`,
while the response action enum omits them. The provider accepts the declared
request filters but does not weaken response validation to invent returned
variants. A response outside the pinned contract fails safely.

All three queries have serialization, authorization-failure and secret-output
protocol tests plus ordinary/Output SDK engine coverage. These complete the
twenty-five pinned GET function registrations, not live verification or release
readiness.
