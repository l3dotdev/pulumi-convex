<!-- Generated from provider/schema.json. Do not edit by hand. -->

# CodeDeployment API

`convex:index:CodeDeployment` · `@l3dev/pulumi-convex.CodeDeployment`

Workspace code-release receipt for an existing hosted target; never creates/deletes the backend, clears code or rolls back data. Uses the application's installed lockfile-controlled convex 1.52.0 CLI with Node >=22 in an isolated copy. Existing prod/dev/preview/custom paths and dry-run suppression are fixture-verified, not live-verified. Import/static lookup unsupported. dryRunOnPreview defaults false; no validation guarantee on no-change previews or data rollback/full code-drift guarantee.

## Inputs

| Property | Type | Required | Default | Secret |
| --- | --- | --- | --- | --- |
| `allowDeletingLargeIndexes` | `boolean` | false | — | false |
| `allowUnstagingSchema` | `boolean` | false | — | false |
| `auditMessage` | `string` | false | — | false |
| `codegen` | `boolean` | false | — | false |
| `deployKey` | `string` | true | — | true |
| `deploymentName` | `string` | true | — | false |
| `dryRunOnPreview` | `boolean` | false | `false` | false |
| `redeployTrigger` | `string` | false | — | false |
| `releaseFingerprint` | `string` | false | — | false |
| `sourceFingerprint` | `string` | false | — | false |
| `sources` | `convex:index:Sources` | false | — | false |
| `timeoutSeconds` | `integer` | false | `600` | false |
| `typecheck` | `convex:index:TypecheckMode` | false | `"enable"` | false |
| `workingDirectory` | `string` | true | — | false |
| `workspaceRoot` | `string` | false | — | false |

### `allowDeletingLargeIndexes`

Explicit narrow acknowledgment for deleting large indexes on a real push; does not bypass index-creation/backfill checks or all confirmations.

### `allowUnstagingSchema`

Explicit acknowledgment for discarding a staged validator. Default false; not blanket confirmation.

### `auditMessage`

Optional non-secret single-line deployment audit message, up to 1024 bytes; tracked as release intent.

### `codegen`

Generate bindings only inside the isolated execution copy; default true.

### `deployKey`

Required secret deployment-specific dev/prod/existing-preview/custom key whose encoded name matches deploymentName. No project/provisioning key, ambient key, old-state key or management-token fallback.

### `deploymentName`

Exact existing hosted deployment name. Target changes replace the code receipt without deleting either backend.

### `dryRunOnPreview`

Opt-in installed-CLI validation only in genuine preview create/update callbacks with known prerequisites. Default false. No guarantee of execution on no-change previews or full deployment rehearsal.

### `redeployTrigger`

Optional stable non-secret redeploy label. Changing it deliberately requests another push; do not generate a new value every evaluation.

### `releaseFingerprint`

Provider-computed effective release intent, excluding credentials and preview-only policy. Do not set manually.

### `sourceFingerprint`

Provider-computed non-secret source/config/lock/CLI fingerprint. Check recomputes it; do not set manually. Apply verifies the reviewed snapshot before executing.

### `sources`

Declared sources: app-relative includes/excludes and workspace-relative additionalPaths. Omitted/empty includes tracks the literal functions directory from the app's convex.json (default convex/; without config, react-scripts apps use src/convex/). Explicit includes overrides that default. Required manifests/config/locks always tracked; env/generated/cache/dependency bytes excluded from public source hashes.

### `timeoutSeconds`

Bounded runtime/process timeout (1–1800 seconds), default 600. A timeout can occur after remote work; never blindly retried.

### `typecheck`

Verified typecheck policy: enable (default) or disable. No silent try/fallback.

### `workingDirectory`

Installed application directory on the provider host. Files must exist during planning/apply; no remote build/archive or implicit installation.

### `workspaceRoot`

Declared workspace root containing the app and pnpm-lock.yaml; defaults to the nearest ancestor lockfile. Imported workspace sources must be declared.

## Outputs

| Property | Type | Required | Default | Secret |
| --- | --- | --- | --- | --- |
| `allowDeletingLargeIndexes` | `boolean` | false | — | false |
| `allowUnstagingSchema` | `boolean` | false | — | false |
| `appliedAt` | `number` | false | — | false |
| `appliedCliVersion` | `string` | false | — | false |
| `attemptedFingerprint` | `string` | false | — | false |
| `auditMessage` | `string` | false | — | false |
| `codegen` | `boolean` | false | — | false |
| `deployKey` | `string` | true | — | true |
| `deploymentName` | `string` | true | — | false |
| `deploymentUrl` | `string` | false | — | false |
| `dryRunOnPreview` | `boolean` | true | `false` | false |
| `lastAppliedFingerprint` | `string` | false | — | false |
| `observedDeploymentType` | `string` | false | — | false |
| `outcome` | `string` | false | — | false |
| `previewValidation` | `string` | false | — | false |
| `redeployTrigger` | `string` | false | — | false |
| `releaseFingerprint` | `string` | false | — | false |
| `sourceFingerprint` | `string` | false | — | false |
| `sources` | `convex:index:Sources` | false | — | false |
| `timeoutSeconds` | `integer` | true | `600` | false |
| `typecheck` | `convex:index:TypecheckMode` | true | `"enable"` | false |
| `workingDirectory` | `string` | true | — | false |
| `workspaceRoot` | `string` | false | — | false |

### `allowDeletingLargeIndexes`

Explicit narrow acknowledgment for deleting large indexes on a real push; does not bypass index-creation/backfill checks or all confirmations.

### `allowUnstagingSchema`

Explicit acknowledgment for discarding a staged validator. Default false; not blanket confirmation.

### `appliedAt`

Local confirmed-success time in milliseconds, not complete remote-code drift detection.

### `appliedCliVersion`

Installed application CLI version used for the last confirmed real push.

### `attemptedFingerprint`

Release intent whose subprocess started but did not confirm success. Same-intent reconciliation never blindly replays; inspect remote state and change redeployTrigger or sources intentionally.

### `auditMessage`

Optional non-secret single-line deployment audit message, up to 1024 bytes; tracked as release intent.

### `codegen`

Generate bindings only inside the isolated execution copy; default true.

### `deployKey`

Required secret deployment-specific dev/prod/existing-preview/custom key whose encoded name matches deploymentName. No project/provisioning key, ambient key, old-state key or management-token fallback.

### `deploymentName`

Exact existing hosted deployment name. Target changes replace the code receipt without deleting either backend.

### `dryRunOnPreview`

Opt-in installed-CLI validation only in genuine preview create/update callbacks with known prerequisites. Default false. No guarantee of execution on no-change previews or full deployment rehearsal.

### `lastAppliedFingerprint`

Last confirmed successful real-push fingerprint. Preview, skipped validation and later remote timestamps never manufacture it.

### `outcome`

Historical succeeded or uncertain execution evidence. Prior successful metadata is retained when a later subprocess fails.

### `previewValidation`

Ephemeral preview result: disabled, skipped or validated. Not a successful real release and not persisted as apply completion evidence.

### `redeployTrigger`

Optional stable non-secret redeploy label. Changing it deliberately requests another push; do not generate a new value every evaluation.

### `releaseFingerprint`

Provider-computed effective release intent, excluding credentials and preview-only policy. Do not set manually.

### `sourceFingerprint`

Provider-computed non-secret source/config/lock/CLI fingerprint. Check recomputes it; do not set manually. Apply verifies the reviewed snapshot before executing.

### `sources`

Declared sources: app-relative includes/excludes and workspace-relative additionalPaths. Omitted/empty includes tracks the literal functions directory from the app's convex.json (default convex/; without config, react-scripts apps use src/convex/). Explicit includes overrides that default. Required manifests/config/locks always tracked; env/generated/cache/dependency bytes excluded from public source hashes.

### `timeoutSeconds`

Bounded runtime/process timeout (1–1800 seconds), default 600. A timeout can occur after remote work; never blindly retried.

### `typecheck`

Verified typecheck policy: enable (default) or disable. No silent try/fallback.

### `workingDirectory`

Installed application directory on the provider host. Files must exist during planning/apply; no remote build/archive or implicit installation.

### `workspaceRoot`

Declared workspace root containing the app and pnpm-lock.yaml; defaults to the nearest ancestor lockfile. Imported workspace sources must be declared.

See [workspace boundaries](code-workspaces.md), [lifecycle and limits](code-deployment.md), and the [installed-workspace example](../examples/code-deployment/README.md). Fixture verification is not live acceptance.
