# Convex Management API contract

The provider builds against a reviewed snapshot of Convex's Management API,
rather than downloading a changing specification during normal builds.

## Files

| File                                 | Purpose                                             |
| ------------------------------------ | --------------------------------------------------- |
| `management-openapi.json`            | Exact upstream bytes; never reformat this file      |
| `provenance.json`                    | Source URL, retrieval time, checksum and byte count |
| `contract-exceptions.json`           | Reviewed corrections for missing parameter schemas  |
| `management-openapi.normalized.json` | Deterministic input for client generation           |
| `operations.json`                    | Public mappings, restrictions and test references   |
| `code-compatibility.json`            | Separate installed-CLI compatibility evidence       |
| `evidence/`                          | Supporting contract and behavior notes              |

Operation accounting is not proof of remote access or a comprehensive live pass.
The [support matrix](../../docs/support.generated.md) and
[live results](../../docs/live-verification.md) explain the verification scope.
An empty security declaration does not make restricted team creation public.

## Check the current contract

From the repository root:

```sh
pnpm contract:check
pnpm generate:api:check
```

These checks use the pinned files and fail on stale output, missing mappings or
invalid provenance. They don't fetch a new specification or repair the checkout.
Prepare the pinned Go tools first with `pnpm deps:go`.

To regenerate the client from the existing snapshot:

```sh
pnpm generate:api
```

The generated client is `provider/internal/api/client.gen.go`. It is produced
by the pinned `oapi-codegen` tool and should not be edited by hand.

## Refresh from upstream deliberately

```sh
pnpm contract:refresh
```

This is the command that contacts Convex's public specification endpoint.
It refreshes provenance and regenerates normalized input and client output.
Review those changes together with public mappings and response handling before
accepting the refresh. Unknown operations are not silently assigned support.

Normalization is intentionally narrow: the current allowlist covers 14 missing
path-parameter schemas. Corrections require consistent evidence; unknown gaps,
conflicts and stale allowlist entries fail. Integer formats and OpenAPI 3.1
semantics are preserved rather than weakened to make generation pass.
