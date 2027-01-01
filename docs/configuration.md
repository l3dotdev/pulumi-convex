# Provider configuration

Default providers read the `convex` Pulumi configuration namespace. Explicit
provider instances use the same inputs and can be passed through standard
resource/invoke options. No process-wide environment is modified.

| Input                       | Environment fallback  | Default / constraints                      |
| --------------------------- | --------------------- | ------------------------------------------ |
| `accessToken`               | `CONVEX_ACCESS_TOKEN` | Required when known; secret                |
| `endpoint`                  | `CONVEX_ENDPOINT`     | `https://api.convex.dev/v1`                |
| `teamId`                    | `CONVEX_TEAM_ID`      | Optional nonnegative decimal int64 string  |
| `insecureDevelopment`       | None                  | `false`; explicit opt-in for HTTP          |
| `requestTimeoutSeconds`     | None                  | `60`; 0.001–900                            |
| `maxRetries`                | None                  | `3`; integer 0–10, safe reads only         |
| `retryMinDelayMilliseconds` | None                  | `100`; 1–60000                             |
| `retryMaxDelayMilliseconds` | None                  | `5000`; at least the base, at most 60000   |
| `credentialContext`         | None                  | `unknown`                                  |
| `maxConcurrentRequests`     | None                  | `5`; integer 1–64, per provider            |
| `requestsPerSecond`         | None                  | `5`; finite 0.1–100, paced starts          |
| `defaultVariableBatchSize`  | None                  | `20`; integer 1–50; 1 disables aggregation |

Explicit values take precedence over environment defaults. An explicit empty
token is invalid, not an invitation to use a different identity. Environment
defaults are snapshotted per provider instance and checked token inputs are secret.
The team ID is only a convenience default; it does not establish global tenancy
or override resource-specific team selection.

Credential contexts are `unknown`, `personalAccessToken`, `teamAccessToken`,
`projectAccessToken`, and `oauth`. This is a caller declaration, not authentication
or proof of remote privileges. It is required for ownership-sensitive
credential resources, which must reject unknown/OAuth-independent ownership that
cannot be established. Use an independently managed bootstrap credential.

Configuration checks make no HTTP requests and never require `token_details`.
Unknown preview values remain unknown, including secret tokens. Configuring an
unknown value cannot build a client from environment defaults or previous state.
Known invalid values still fail checks. Changed provider configuration replaces
the provider instance; unchanged checked inputs converge. Plugin version changes
update the provider rather than being treated as a credential/endpoint replacement.

Request limits apply to all Management API traffic, including invokes, retry
attempts, and recovery reads. Concurrency includes open response bodies. Starts
are paced without a large initial burst; queueing and shared HTTP 429 cooldown
consume the existing logical operation timeout. These defaults are conservative
provider controls, **not measured Convex quotas**. Separate providers do not
share a scheduler, even when they use the same token. Large stacks may need a
larger `requestTimeoutSeconds`; raising `maxRetries` never enables write replay.

Configure a default provider with `pulumi config set --secret convex:accessToken`
and `pulumi config set convex:teamId <decimal-id>`. For managed credentials also
set `convex:credentialContext` to the actual supported context. An explicit
`new convex.Provider(...)` instead accepts the same inputs; pass it as
`{ provider }` to resources and both ordinary/Output functions. The
[infrastructure example](../examples/project-deployment/README.md) and
[discovery example](../examples/discovery/README.md) compile and preview this
routing against fixtures.

Management authentication is not code authentication: `CodeDeployment` requires
its separate target-bound secret `deployKey` and an installed workspace. The
provider token never becomes a CLI fallback. See [code deployment](code-deployment.md).
See [HTTP adapter behavior](management-client.md) for endpoint, retry, and
diagnostic limits.
