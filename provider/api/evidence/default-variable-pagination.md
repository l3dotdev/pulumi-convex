# Default-variable pagination evidence

Verified on 2026-12-28 using public, read-only official sources. No credentials,
live resource reads, or mutations were used. The pinned raw/normalized contracts
and generated HTTP client were not changed.

## Pinned and current public contract

The pinned raw snapshot has SHA-256
`faf085b654ff7eefd40ae1310acc9d1afe38468d92151739c218cf0389455ed0`.
`GET /projects/{project_id}/list_default_environment_variables` declares:

- Path: `project_id`.
- Optional query filters: `name`, `deploymentType`.
- Response: `items` and `pagination`, including `hasMore` and optional
  `nextCursor`.
- No request cursor or limit parameter.

The current [public OpenAPI](https://api.convex.dev/v1/openapi.json) and
[official endpoint documentation](https://docs.convex.dev/management-api/list-default-environment-variables.md)
still expose that same request/response structure. A paginated-looking response
type alone does not establish a supported continuation request.

## Official client evidence

The official Convex repository was inspected at immutable commit
[`135bd67a6c26ee6cc04b85739fa152960e03e459`](https://github.com/get-convex/convex-backend/commit/135bd67a6c26ee6cc04b85739fa152960e03e459)
(committed 2026-12-28).

1. [Dashboard environment-variable adapter, lines 9–21](https://github.com/get-convex/convex-backend/blob/135bd67a6c26ee6cc04b85739fa152960e03e459/npm-packages/dashboard/src/api/environmentVariables.ts#L9-L21)
   reads the response and explicitly throws when `pagination.hasMore` is true:

   ```ts
   if (data?.pagination.hasMore) {
     throw new Error("Unexpected pagination in default environment variables");
   }
   ```

2. [CLI default-variable adapter, lines 12–42](https://github.com/get-convex/convex-backend/blob/135bd67a6c26ee6cc04b85739fa152960e03e459/npm-packages/convex/src/cli/lib/defaultEnv.ts#L12-L42)
   reads one tuple using exact `name` and `deploymentType` filters, and lists
   defaults using the deployment-type filter. Neither path submits a continuation
   cursor.

These are source-level contract/usage findings, not live verification that every
deployed server will always return `hasMore: false`.

## Approved provider behavior

- Preserve the pinned wire schema and typed client unchanged; do not add an
  invented cursor parameter or broaden normalization.
- Read a resource tuple using the declared exact-name/type filters and verify
  returned name/type membership, including coalesced entries.
- Require a complete response. Unexpected `hasMore: true` must fail with a
  secret-safe unsupported-pagination diagnostic, even if a cursor is supplied.
  Never infer absence or success from a potentially incomplete page.
- Keep ordinary authorization, missing-parent, secret-value, and duplicate-tuple
  protections.
- Continue normal cursor traversal for operations such as custom-role listing
  that actually declare verified pagination request controls.

## Approved planning correction

The original task 6.3 and deployment-configuration scenario required a successful
later-page default-variable lookup. That behavior cannot be demonstrated through
this verified request contract.

The user approved replacing that expectation with complete filtered lookup and
fail-closed unexpected-pagination tests, and aligning both capability specs and
the design. No other operation's supported pagination requirements were weakened.
The change artifacts now contain that correction.
