# Restricted team creation: execution disabled

`operations.TeamCreation` is a **restricted/unverified** surface requiring
`name`, `defaultRegion`, `executionKey`, and
`acknowledgeRestrictedAccess: true`. Acknowledgment does **not** enable it.

Real create unconditionally fails before receipt allocation or HTTP requests.
Preview is mutation-free. There is no configuration switch, anonymous attempt,
alternate credential/endpoint or generic HTTP escape hatch to bypass the guard.

## Official evidence and unresolved prerequisite

Reviewed 2026-12-29:

- The [official reference](https://docs.convex.dev/management-api/create-team)
  reserves this endpoint for approved integrations and directs applicants to
  `platforms@convex.dev`.
- The pinned OpenAPI declares empty security and typed HTTP 201 `TeamResponse`.
  Empty security does **not** establish approved authentication or anonymous access.
- No official approved-integration authentication workflow has been established.
  PAT/OAuth/team-token support elsewhere is not evidence for this endpoint.

Enabling requires official authentication evidence, a reviewed implementation
change, and separate live authorization. This does not block other resources.

## Verification and output

Public create rejects even when acknowledged, before network access. Check
validates acknowledgment/name/pinned region; preview does not execute.
A **non-public fixture-only call** verifies the fixed request and typed 201
response, exact int64 team ID, false suspended status, optional region and
200/403 rejection without fallback/replay.

The typed projection `team` contains `id`, `name`, `slug`, `suspended` and
optional `defaultRegion`. It cannot be obtained through the disabled public path.
This is not team CRUD and offers no team delete. Live support remains
**not verified**, not passed.
