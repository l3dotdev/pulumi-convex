# Cloud deployment lifecycle

`convex:index:Deployment` owns one cloud backend independently of its project.
Creation supports `dev`, `prod`, `preview`, and `custom`; it does not deploy code
or create credentials. `projectId` is a canonical nonnegative decimal int64
string, including IDs larger than JavaScript's exact integer range.

The server-generated deployment **name** is the Pulumi ID and import identity.
The numeric `deploymentId` is metadata only. Local deployment records are
discovery-only: cloud-resource reads, imports, and deletion reject them.

`deploymentUrl` is the exact Management API response, including regional
hostnames. The provider never synthesizes a US URL from the name. Region,
class, reference, default status, type, expiration, and explicit setting
overrides are authoritative metadata. `lastDeployTime` is advisory; neither
it nor `metadataComplete` proves code, health, or readiness.

An omitted region/class uses the API's creation default. Optional unmanaged
settings are not adopted merely because a read returned them. Preview with
unresolved project dependencies performs no API mutation.

Deletion removes the backend and its data, not merely a deployment receipt.
Use Pulumi `protect` for valuable infrastructure. Convex soft-deletion/recovery
has a seven-day window and limitations: recovery does not restore custom
domains, expiration, or default status. Recovery is a separate explicitly
triggered action, not automatic rollback. Project deletion cascades to remote
deployments, including ones not individually owned by the stack.

Confirmed 404 absence is idempotent; forbidden or transient reads remain
errors. When creation returns a valid name but invalid later metadata, partial
state retains that identity for reconciliation. A lost/invalid creation
response is not retried automatically: inspect remote state before retrying.

Offline fixtures exercise all four deployment types across the four pinned
regions. These are contract fixtures, not live Convex acceptance evidence.

## Managed settings and explicit resets

Class, reference, deployment type, default status, dashboard confirmation,
client logging, and expiration use in-place updates. Region changes are
replacements, not PATCH requests.

For `dashboardEditConfirmation` and `sendLogsToClient`, use one mode:

| Input      | Effect                                      |
| ---------- | ------------------------------------------- |
| Omitted    | Preserve the remote override; do not manage |
| `enabled`  | Explicit `true` override                    |
| `disabled` | Explicit `false` override                   |
| `default`  | Explicit API `null` reset to type default   |

Expiration uses an object:

- `{ mode: "at", at: 1900000000000 }`: exact integer milliseconds.
- `{ mode: "never" }`: clear expiration with API `null`.
- Omitted: preserve remote expiration; preview deployments may expire by default.

`never` plus `at` is a conflict. Modes avoid relying on JavaScript `null`
surviving Pulumi serialization. The API enforces time-relative expiration and
team-entitlement limits. Do not use a continually changing timestamp expression
unless a continually changing expiration is intended.

The PATCH success response is bodyless; a separate GET refreshes metadata.
If that follow-up fails, partial state retains the deployment name and marks
metadata incomplete. Reconciliation reads before retrying any still-needed
change; a successful reset is not blindly repeated. Reset modes normalize
against authoritative nullable overrides, not guessed effective defaults.

## Replacement and uniqueness

Region changes replace the backend. Retaining a project-unique reference, or
retaining the same default deployment slot, requires **delete-before-create**
and therefore downtime/data-loss risk. Pulumi protection prevents that deletion
until explicitly removed. A non-default backend with a new/generated reference
can use create-before-delete instead.

Detailed diffs identify `region` as the replacement cause. Read-only project
listings check known reference and production-default conflicts before affected
updates/replacements and real creation. Conflicts fail without deleting or
adopting another deployment. Convex remains authoritative for concurrent changes
and member-scoped development defaults; the provider does not assume that
another member's default belongs to the current caller.

References must follow the pinned API's length/character/reserved-name rules.
When changing a default deployment's type, explicitly set `isDefault` for the
new type. Only dev/prod may be default; creation rejects `isDefault` entirely
for preview/custom, whereas updates can explicitly clear it to `false`.

## Project transfer

Changing `projectId` requires `allowProjectTransfer: true` in the desired inputs.
The provider reads both projects to verify the same team before transferring;
the API still enforces caller permissions. Production transfers require project
admin access to both projects. No-consent, cross-team, or inaccessible
destinations never fall back to deletion/replacement.

Transfer uses a bodyless 204 response followed by a read of the **same name**.
If a later read or settings update fails, partial state retains the known new
association. Reconciliation reads first and does not automatically transfer a
successfully moved backend again. An ambiguous failed transfer remains
uncertain; inspect remote state before explicitly retrying.

Transfer and region replacement must use separate applies, so an intended
in-place move cannot silently become backend destruction. After a completed
move, consent can be removed without another transfer. A refresh never invents
transfer consent from the deployment's current association.

## Import and refresh

Import `convex:index:Deployment` using the cloud deployment name, **not** its
numeric metadata ID, reference, URL, or deploy key. Import performs reads only.
The reconstructed minimal inputs are `projectId` and `deploymentType`; region,
class, reference, default status, nullable settings, and expiration remain
unmanaged unless explicitly supplied. All are still exposed in outputs.

To adopt a setting, specify its desired value or mode. Refresh updates inputs
for settings already owned by the resource using authoritative remote values,
so subsequent diffs can detect drift. Unrelated optional settings are not
adopted. An explicit `default` reset or `never` expiration clear stays normalized
after refresh and does not produce a perpetual diff. Out-of-band project moves
remain subject to transfer consent; refresh does not authorize moving back.
