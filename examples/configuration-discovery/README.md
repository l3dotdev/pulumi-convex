# Credential/configuration discovery without mutation

This public-SDK program demonstrates ordinary Promise and dependency-aware
Output queries for all eleven credential/configuration/team discovery routes. It
creates only two Pulumi provider objects and performs **no Management API
writes**, even on apply or destroy.

Use an independently managed PAT for metadata discovery. The token-details
route uses a separately selected team/project token: its declared result
variants do not make it a universal PAT authentication check. API
authorization, entitlements and member-scoped visibility remain authoritative.
No fallback identity or implicit token-details probe is used.

After root `pnpm install --frozen-lockfile` and `pnpm build`, install the matching
native candidate plugin explicitly until release packaging is ready. Select a
stack here and set:

```sh
pulumi config set --secret accessToken
pulumi config set --secret detailsAccessToken
pulumi config set teamId <canonical-decimal-team-id>
pulumi config set projectId <canonical-decimal-project-id>
pulumi config set deploymentName <existing-deployment-name>
pulumi config set auditFrom <start-milliseconds-since-epoch>
pulumi config set auditTo <end-milliseconds-since-epoch>
pulumi preview
```

Both providers use the default production endpoint unless explicitly configured.
Fixture testing supplies separate `endpoint`/`detailsEndpoint` values with the
explicit `insecureDevelopment` opt-in. No live command is run by ordinary tests.

## Secrets and visibility

- Key/token queries expose **metadata only**, never usable keys/tokens.
  IDs are exact decimal strings, not assumed revocation selectors.
- PAT metadata is scoped to the authenticated user. Team-token metadata is
  scoped to tokens created by the authenticated member. Empty results do not
  establish global absence, ownership, or revocation safety.
- Default-variable values are secret in the provider schema and protocol.
  **Prefer `listDefaultEnvironmentVariablesOutput`** to preserve secrecy.
  Standard Pulumi Promise invokes unwrap secret markers; the example explicitly
  wraps that Promise with `pulumi.secret(...)` before exporting it. Do not log,
  export, or transform an unwrapped Promise result as ordinary public data.
- Default variables are future-deployment defaults, not the running
  deployment environment. Coalesced deployment-type associations are retained.
  No propagation or environment writes occur.
- Member and pending-invitation queries are PAT-only; audit queries permit PATs
  or team tokens. Email fields, audit JSON metadata, and audit client metadata
  are secret outputs; their Promise results are explicitly rewrapped too.
- Audit queries use an explicit integer time range, not a changing implicit
  clock. Actor variants retain exact member/token IDs, including legacy token
  ID `0`. Arbitrary audit metadata is secret JSON text to avoid rounding IDs.

The example also preserves integration-managed key variants, team/project token
detail variants, pending/verified domain metadata, and exact ordered role
allow/deny statements. Listing roles never assigns, invites, or detaches members.

Personal/team token and role lists return one cursor page. Reuse a returned
cursor with the same scope and filters for more results. Keys, domains, and
default variables have no invented pagination inputs. Unexpected incomplete
default-variable pagination fails safely rather than claiming complete results.

The exact program compiles and runs against local fixtures with independent
provider credentials/endpoints, both token-detail variants, encrypted default
values, and zero writes. Live verification has not been run.
See [discovery semantics](../../docs/discovery.md).
