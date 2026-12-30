# code-deployment Specification

## Purpose

Deploy Convex backend code from an installed local or CI workspace while keeping infrastructure ownership, optional preview validation, credentials, and last-successful-release state explicit.

## Requirements

### Requirement: Separate code and infrastructure ownership

The package SHALL expose a code-deployment resource separate from the cloud deployment resource. Code deployment SHALL push functions, schema, indexes, and components to an existing explicit target without provisioning, replacing, or deleting that target.

#### Scenario: A backend is provisioned before code is pushed
- **WHEN** code deployment depends on a cloud deployment and its deployment-specific key
- **THEN** apply waits for those resolved inputs and pushes to that deployment without creating another backend

#### Scenario: Code deployment is removed
- **WHEN** the code resource is deleted from the stack
- **THEN** the provider removes only its release state and leaves deployed code, backend infrastructure, and application data intact

### Requirement: Installed workspace execution

Code deployment SHALL use a compatible Node.js runtime and the application's already installed, lockfile-controlled Convex CLI on the provider execution host. It SHALL NOT implicitly install dependencies, fetch a latest CLI, or require CLI availability for infrastructure-only operations.

#### Scenario: The application CLI is unavailable
- **WHEN** apply requests code deployment but the workspace has no usable installed Convex CLI
- **THEN** the operation fails with installation guidance without downloading a package or starting a login flow

#### Scenario: Only infrastructure is managed
- **WHEN** a stack contains no code-deployment resource
- **THEN** management API operations require neither the Convex CLI nor Node.js in the native provider

### Requirement: Deterministic source change detection

Code deployment SHALL track a deterministic fingerprint of declared source inputs, imported workspace sources, relevant configuration, manifests, lockfiles, CLI version, and deployment-affecting options. Generated outputs and caches SHALL NOT cause perpetual redeployment.

#### Scenario: An imported workspace package changes
- **WHEN** a tracked package imported by the backend changes but the backend directory path does not
- **THEN** preview identifies a code change and apply pushes the updated backend

#### Scenario: Only generated output changes
- **WHEN** code generation updates excluded generated files without changing deployment inputs
- **THEN** that change alone does not schedule another code push

#### Scenario: The application configures a custom functions directory
- **WHEN** source includes are omitted or empty and the application's `convex.json` sets `"functions"` to a safe application-relative directory
- **THEN** the provider fingerprints and stages that literal directory recursively, retains required configuration tracking and exclusions, and detects later source or configured-path changes

#### Scenario: Default source selection matches the installed CLI
- **WHEN** source includes are omitted or empty and the application omits `"functions"` or `convex.json`
- **THEN** source selection defaults to `convex/`, except that an application without `convex.json` declaring `react-scripts` uses `src/convex/`, matching the pinned CLI

#### Scenario: Explicit includes override automatic source selection
- **WHEN** the user supplies nonempty source includes
- **THEN** those patterns replace automatic functions-directory selection without omitting required manifests, configuration or lockfiles

#### Scenario: Automatic source configuration is invalid or unsafe
- **WHEN** automatic selection encounters malformed JSON, a non-object config, a non-string or empty `"functions"`, or a path escaping the application or selecting an excluded directory
- **THEN** source capture fails before executing the CLI and does not echo config contents

### Requirement: Convergent code updates

Create SHALL push code, and update SHALL push when the effective source fingerprint or explicit redeploy trigger changes. An unchanged apply SHALL not launch a deployment. Changing only preview-validation policy or authentication credentials SHALL not constitute a new code release.

#### Scenario: A deployment is applied twice
- **WHEN** source, deployment-affecting settings, and the redeploy trigger are unchanged
- **THEN** the second apply does not run a deployment command

#### Scenario: Preview validation is enabled
- **WHEN** only `dryRunOnPreview` changes from false to true
- **THEN** the provider updates its preview policy without performing a real code deployment

### Requirement: Explicit target-bound authentication

The code resource SHALL require a secret deployment-specific key matching the requested cloud deployment. It SHALL reject project-wide and preview-provisioning keys and SHALL not fall back to ambient target selection, saved logins, management credentials, or another deployment after validation fails.

#### Scenario: A preview provisioning key is supplied
- **WHEN** the resource receives a project preview key capable of creating preview deployments
- **THEN** validation rejects it without claiming, creating, or replacing a preview deployment

#### Scenario: The supplied key names a different deployment
- **WHEN** the key's target differs from the explicit deployment name
- **THEN** the provider fails before pushing code or evaluating a remote dry-run

### Requirement: Optional preview dry-run

`dryRunOnPreview` SHALL default to false. When enabled for a planned code-resource create or update preview and required inputs are known, the provider SHALL run the installed CLI's supported `deploy --dry-run` path. A known-input validation failure SHALL fail preview rather than silently report success.

#### Scenario: Preview validation is disabled
- **WHEN** preview runs with `dryRunOnPreview` false or omitted
- **THEN** the provider calculates the planned source change without launching the deployment CLI

#### Scenario: A known target is validated
- **WHEN** a planned code preview enables dry-run with a known compatible workspace, target, and key
- **THEN** the provider runs dry-run validation without pushing live code and surfaces a validation failure as a preview failure

### Requirement: Unknown preview prerequisites are visible skips

Unknown preview inputs SHALL remain unknown. When target, key, workspace, or deployment-affecting inputs needed for validation are unresolved, the provider SHALL skip dry-run with a diagnostic and SHALL NOT create dependencies or substitute stale values to validate a different target.

#### Scenario: A new key has no value yet
- **WHEN** dry-run is enabled but the deployment key is unknown during preview
- **THEN** preview reports that code validation was skipped and performs no key creation or fallback authentication

### Requirement: Version-tested dry-run safety

Preview validation SHALL require tested CLI compatibility and suppression of automatic integration provisioning/configuration. Unsupported versions or settings SHALL fail safely. Dry-run SHALL not trigger code/schema activation, backend creation/deletion, arbitrary build hooks, or post-deploy functions.

#### Scenario: AuthKit preflight would change configuration
- **WHEN** the workspace config enables an AuthKit path that could mutate deployment variables or integration settings
- **THEN** the runner suppresses that path using tested behavior or rejects validation before executing it

#### Scenario: CLI safety behavior is unverified
- **WHEN** the installed CLI version is outside the tested dry-run compatibility policy
- **THEN** enabled preview validation fails with compatibility guidance instead of executing an assumed-safe command

### Requirement: Honest preview validation outcomes

Dry-run validation SHALL be documented as executable application tooling with possible network evaluation and isolated local generation, not as an offline sandbox or guaranteed full deployment rehearsal. A skipped or successful dry-run SHALL not update the last-applied release fingerprint or claim remote code was deployed.

#### Scenario: Dry-run succeeds
- **WHEN** the CLI validates a proposed release successfully
- **THEN** preview reports validation success separately from the unchanged last-successful-apply state

#### Scenario: No code change is planned
- **WHEN** the engine does not schedule a code-resource create or update preview
- **THEN** documentation does not promise that enabling dry-run causes an independent validation on every preview

### Requirement: Preserve the caller's workspace

CLI execution SHALL preserve the caller's source/configuration files while supporting the installed workspace dependency graph. Generated files and temporary credential material SHALL be isolated and cleaned up; credentials SHALL not be written into the application's checked-out env files.

#### Scenario: CLI code generation writes files
- **WHEN** apply or preview validation runs a CLI codegen path
- **THEN** generated changes are confined to the execution workspace and the caller's checked-out files are unchanged

#### Scenario: Workspace links are used
- **WHEN** a pnpm application imports declared packages outside its immediate backend directory
- **THEN** the execution workspace preserves those imports and includes their tracked sources in the fingerprint

### Requirement: Secret-safe bounded process execution

The provider SHALL use bounded, noninteractive process execution with cancellation, target-isolated environment, and secret-safe diagnostics. Credentials SHALL not be passed as command-line arguments or exposed in process output forwarded to Pulumi.

#### Scenario: The CLI emits a secret
- **WHEN** subprocess output includes a known deployment key or secret environment value
- **THEN** captured diagnostics redact it before it reaches public logs

#### Scenario: Execution is canceled
- **WHEN** a deployment or dry-run exceeds its deadline or receives cancellation
- **THEN** the provider attempts to stop its process tree, reports the outcome, and cleans temporary credential material without claiming the server necessarily rolled back

### Requirement: Verified source and failure outcomes

Apply SHALL verify that the execution workspace matches the planned fingerprint before pushing. Failed or uncertain deployments SHALL not advance the last-successful fingerprint or be automatically replayed by the provider. Diagnostics SHALL distinguish local validation failure from a potentially completed remote push.

#### Scenario: Source changes after planning
- **WHEN** apply finds a different source snapshot from the one represented by its planned fingerprint
- **THEN** it fails before pushing and requests a new plan instead of silently deploying unreviewed inputs

#### Scenario: The process fails after a possible push
- **WHEN** a deployment exits unsuccessfully or times out after remote work may have completed
- **THEN** the provider preserves prior successful-release evidence and reports uncertainty without immediately rerunning deployment

### Requirement: Refresh and import limitations

Refresh SHALL read target existence and preserve historical release state without invoking the deploy CLI. It SHALL not claim that deployment timestamps prove matching remote source. Initial code-resource import SHALL be rejected because remote metadata cannot reconstruct the workspace and fingerprint.

#### Scenario: Code changes outside Pulumi
- **WHEN** refresh observes a later deployment timestamp without a verifiable matching source identity
- **THEN** it does not report that the remote code is synchronized to the recorded local fingerprint

#### Scenario: Code-resource import is requested
- **WHEN** a consumer attempts to import only the code-release resource
- **THEN** the provider explains that a declared workspace and explicit apply are required rather than manufacturing source state

### Requirement: Explicit rollback and destructive-change limits

The code resource SHALL preserve CLI destructive-change safeguards unless narrowly typed acknowledgments are supplied for apply. Reapplying older source SHALL be described as another deployment, not automatic reversal of data, schema, index, or integration effects.

#### Scenario: A destructive index change requires approval
- **WHEN** noninteractive apply encounters a protected change without its explicit acknowledgment
- **THEN** the provider fails with guidance instead of approving every CLI confirmation

#### Scenario: An earlier source revision is applied
- **WHEN** a consumer intentionally deploys an older workspace revision
- **THEN** the provider treats it as a new code deployment and does not promise data rollback or inverse migrations
