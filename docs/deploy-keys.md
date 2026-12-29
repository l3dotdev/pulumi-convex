# Deploy keys and preview deploy keys

`DeployKey` owns one independently minted deployment key.
`PreviewDeployKey` owns one project preview-provisioning key; it does not
provision a preview deployment. The latter is not a deployment-specific key for
code pushes.

Both have generated TypeScript bindings, unit/protocol fixtures, and engine
lifecycle/expiration/rotation/import tests. Engine cases also verify encrypted
secret outputs and prior-state retention after ambiguous replacement responses.
Separately gated live acceptance cases are present but have not been run.
Nothing here establishes a release-ready or live-verified API.

## Authentication and ownership

Use an explicit provider with a secret, independently managed bootstrap token
and a truthful `credentialContext` of `personalAccessToken`, `teamAccessToken`,
or `projectAccessToken`. This declaration is a prerequisite, not proof of remote
privilege: actual authorization remains the API's decision.

OAuth and unknown contexts are rejected before real creation or revocation.
Convex can reuse an OAuth-granted token rather than mint an independently owned
key, so destructive lifecycle ownership cannot safely be assumed. Configuration
and previews never make a token-details request to guess independence.

## Inputs and outputs

- `DeployKey.deploymentName`: the deployment scope.
- `PreviewDeployKey.projectId`: canonical decimal project scope.
- Optional `name`: an explicit unique metadata name. Omission allocates a fresh
  public random name on real creation, not during Check/preview.
- Optional `expiration`: `{ mode: "at", at: <integer milliseconds> }` or
  `{ mode: "never" }`. Omission uses the API default. Convex validates the
  relative requirement of at least 30 minutes in the future.
- Optional `DeployKey.allowedActions`: a nonempty list of pinned deployment
  actions such as `deployment:deploy`. Wildcards and invented actions are
  rejected. Duplicates/order are normalized as a set. Omission inherits the
  caller's permitted actions at creation, not unlimited privilege. Removing an
  explicit action restriction replaces the key to obtain that inheritance.
- Optional `rotationTrigger`: explicit replacement intent. An unchanged trigger
  never mints another key.

`deployKey` / `previewDeployKey` are optional secret outputs because the original
value is unavailable after metadata-only import. Successful creation preserves
the value across refresh. `metadataId`, `observedName`, `creationTime`,
`expiresAt`, `creatorId`, and `managed` expose API metadata without putting
secrets in identity. Deployment keys also expose `observedAllowedActions`.

Expiration, scope, name, permission, and rotation changes require replacement.
New generated or nonconflicting names permit create-before-delete; the same
explicit name in the same scope requires delete-before-create and can
interrupt clients. Review the plan and protect valuable keys.

## Import, refresh, and deletion

Supported non-secret import forms:

```text
v1/deploy-key/<deployment-name>/<token-metadata-id>
v1/preview-key/<project-id>/<token-metadata-id>
```

Import reconstructs metadata inputs but never recovers a credential, silently
rotates, or expands ownership to another token. Refresh does not renew expired
keys. Supply a separately managed usable key wherever a consumer requires a
secret after import; do not substitute the metadata ID.

Deletion prefers a stored identity-bound secret. Metadata-only deletion instead
resolves the exact metadata ID to a unique current name, including managed
preview-key metadata when checking for ambiguity. Duplicate names fail safely.
Confirmed missing keys/scopes are idempotent; denied reads remain errors.
Identifiable active-provider material is never revoked.

## Uncertain outcomes

Creates are not automatically replayed. A failed or ambiguous correlation read
after accepted creation can leave a credential in the remote scope without a
known metadata ID. In that case no synthetic ID, fabricated secret, or guessed
revocation is returned. Inspect the remote scope and import verified metadata
before intentionally retrying. A known metadata ID with an unusable secret or
unrepresentable timestamp is retained as partial state for remediation.

Same-scope mutations are serialized within each resource controller, not across
provider processes/stacks or external clients. Name checks are not remote
reservations. See [credential ownership](credential-ownership.md) for visibility,
selector, alias, and bootstrap limitations.
