# Domain validation and short-lived local AI tokens

## `operations.CustomDomainValidation`

An explicit execution key requests revalidation of a deployment's **unverified**
custom domains. The bodyless response establishes only `submitted`. Pending DNS
remains pending; the provider does not poll, declare it verified, edit DNS,
attach domains, or recreate attachments.

Use `listCustomDomains` independently to inspect metadata. Refresh and unchanged
apply retain history without requests; deletion forgets only the receipt.

## `operations.LocalAiGatewayToken`

Before minting, real create reads the exact deployment and requires the supported
**local** variant with matching name. Cloud, wrong-name or unavailable metadata
fails without minting. Preview does not read or mint.

Omitted `attribution` sends the required API object `{}` with all claims absent,
not an inferred caller. Optional `componentPath`, `functionName` and
`functionType` preserve supplied values. Attribution is not a permission grant.

A usable token response produces `succeeded` with secret output `token`.
The output is optional because uncertain/invalid responses cannot fabricate it.
It is encrypted in engine state and retained by refresh.

This JWT is **short-lived**, not a permanent integration secret. Expiry does not
cause drift, refresh minting, or automatic renewal. Inspect the target and
intentionally change `executionKey` to mint again. Receipt deletion neither
revokes it nor deletes the backend. No client-side expiry reconstruction controls
lifecycle.

Both resources replace on any action/key change. No-op, refresh, import rejection,
uncertainty and state-loss limits follow [shared receipts](operation-receipts.md).
There is no remote receipt service or exactly-once guarantee.

Protocol and production-plugin engine fixtures cover pending validation,
local/cloud checks, attribution, unknown previews, encrypted secret retention,
and explicit remint after simulated expiry. No live validation/mint was run.
