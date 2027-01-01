# Management API adapter

Each `management.Client` snapshots its own token, endpoint, and timeout. Explicit
configuration overrides `CONVEX_ACCESS_TOKEN` / `CONVEX_ENDPOINT`; an explicitly
empty value is an error, not a request to switch identity. The default endpoint
is `https://api.convex.dev/v1`. Plain HTTP requires `insecureDevelopment`.

All requests are checked against the configured origin and base path before
authentication is attached. Host overrides, escaped/traversing paths, and every
redirect are rejected. TLS verification is not disabled by the HTTP development
option. A custom transport exists for controlled TLS/HTTP fixtures.

Use the generated `API` request methods and handwritten `Decode[T]`, not generated
`WithResponses` helpers. The decoder consults the embedded pinned contract for
the exact method/path's status and body shape: 201 is required for team, team
token, and role creation; transfer accepts bodyless 204. It checks required
JSON fields, including nested pagination metadata, and typed decoding. Domain adapters additionally validate
identity, semantic constraints, and union selection.

Success reads are limited to 8 MiB and error reads to 64 KiB. Responses are closed
on all decode paths. Malformed or missing required creation bodies produce an
uncertain-outcome error rather than an invented identity or secret.

Diagnostics expose only the pinned operation name, numeric status, local failure
category, and a small reviewed error-code allowlist. Unknown codes, raw messages,
headers, URLs, response bodies, and raw transport/JSON errors are not retained.
Cancellation/deadline identity is preserved through `errors.Is`. Authorization
errors remain distinct from missing-object errors.

These checks provide HTTP-contract evidence only, not live Convex verification.

## Retries

Handwritten operations use `Call[T]` with an exact catalog method/path key and a
typed generated request callback. The HTTP doer checks that the actual method
and path match that key; a read policy cannot accidentally authorize replay of
a mutation. Mutation idempotency headers are removed to avoid enabling automatic
HTTP-transport replay.

The operation inventory defaults to **never retry**. Individually catalogued GET
operations opt into `safe-read`: transport failures and 408/429/500/502/503/504
responses may retry. Authentication, authorization, missing, malformed-success,
and other terminal responses do not. No mutation, including delete or minting,
is automatically replayed by this adapter.

Defaults are three retries with 100 ms exponential base delay, equal jitter, and
a 5 s maximum delay. Configurable bounds are 0–10 retries and 1 ms–1 minute
delays. Valid Retry-After seconds/dates are honored. If server guidance exceeds
the local delay bound, the call stops rather than retrying too early.
The operation timeout covers all attempts, response reads, and backoff; both
requests and waits respond to caller cancellation.

## Shared admission control

Each configured client owns a FIFO-ready admission queue. Request starts are
paced by `requestsPerSecond` (default 5) and outstanding requests are limited by
`maxConcurrentRequests` (default 5), including response-body consumption.
Closing a body releases its permit exactly once; failed or canceled requests
also release permits. Backoff does not hold a permit. Every retry and raw
generated API request passes through the same guard.

HTTP 429 updates a shared cooldown using valid Retry-After guidance, including
guidance longer than the local retry delay maximum. Missing/malformed guidance
uses bounded jittered backoff. Existing in-flight work is not recalled, and
cooldown never authorizes mutation replay. HTTP 500 is a server failure, not
proof of throttling.

Queue waiting consumes the logical timeout; raw calls are also bounded. Work
canceled before dispatch is not reported as a possibly committed mutation.
Cancellation after dispatch remains conservative. Clients do not share quotas,
credentials, or cooldown state across provider instances.

Default-variable writes additionally coordinate per project and aggregate only
verified default-only upserts. Their [batching and recovery rules](default-environment-variable.md)
preserve individual tuple ownership and do not change the `never` mutation retry
policy. Batching reduces write requests, while admission control also protects
verification reads and other resource types.

## Pagination and query filters

Public list functions are single-page operations with explicit continuation
metadata. Resource lookups use `WalkPages` / `Find`, following `hasMore` and opaque
cursors until a conclusive match or terminal page. Empty pages with continuations
are not absence. Missing or repeated cursors, traversal limits, fetch errors, and
cancellation are errors rather than a fabricated missing resource.

`OptionalQuery` treats absent/null optional filters as omitted. Explicit false,
zero, and empty strings remain values. This policy is distinct from explicit
null/reset semantics in JSON mutation bodies. Typed generated request builders
preserve repeated `tag` filters in order, with escaping of embedded commas,
plus signs, spaces, and ampersands; they do not collapse tags into CSV.
