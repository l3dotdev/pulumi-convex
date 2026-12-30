# project-deployments Specification

## Purpose

Allow Pulumi users to own Convex projects and cloud deployments independently, with predictable identity, reconciliation, import, update, and deletion behavior.

## Requirements

### Requirement: Independent project and deployment ownership

Project creation SHALL create a project without implicitly provisioning a deployment. Cloud deployments SHALL be managed through separate deployment resources with explicit project dependencies.

#### Scenario: A project is created alone
- **WHEN** a program declares only a project resource
- **THEN** the provider creates the project without requesting a development or production deployment

#### Scenario: A deployment depends on a project
- **WHEN** a deployment's project ID references a new project's output
- **THEN** deployment creation waits for the project and uses its resolved API identifier

### Requirement: Stable resource identities

Project identity SHALL use the API project ID, and cloud deployment identity SHALL use the server-generated deployment name. Mutable names, slugs, and references SHALL NOT determine identity. Numeric IDs SHALL be validated without lossy conversion.

#### Scenario: A mutable reference changes
- **WHEN** a managed deployment reference is updated
- **THEN** its Pulumi resource ID remains the deployment name

#### Scenario: An invalid ID is supplied
- **WHEN** an imported project ID is malformed or outside supported API integer bounds
- **THEN** validation fails without sending a lossy or truncated identifier

### Requirement: Project reconciliation

Projects SHALL support creation, name/slug/tag updates, read, import, and deletion. Tag updates SHALL replace the managed tag set, and an explicitly empty set SHALL clear tags.

#### Scenario: Project metadata changes
- **WHEN** a user changes a project's name, slug, or tags
- **THEN** the provider updates the existing project without replacing it

#### Scenario: Tags are cleared
- **WHEN** the desired project tags are an empty array
- **THEN** the provider sends a tag-clearing update and a subsequent unchanged update is a no-op

### Requirement: Cloud deployment reconciliation

Deployment resources SHALL support the API's cloud deployment types and expose authoritative deployment name, project, region, class, type, reference, default status, expiration, settings, and deployment URL. Local deployments SHALL be discoverable but SHALL NOT be adopted as managed cloud resources.

#### Scenario: A regional deployment is created
- **WHEN** Convex returns a region-specific deployment URL
- **THEN** the resource exposes that exact URL rather than constructing a URL from the deployment name

#### Scenario: A local deployment is supplied for import
- **WHEN** the target deployment is identified as local
- **THEN** the provider rejects cloud-resource import with an actionable explanation

### Requirement: Explicit setting reset behavior

Nullable deployment settings SHALL distinguish an unmanaged omission, an explicit override, and an explicit reset or expiration clear. Conflicting override and reset inputs SHALL fail validation. Generated TypeScript inputs SHALL represent resets without relying on JavaScript null surviving Pulumi serialization.

#### Scenario: A setting is reset
- **WHEN** a consumer explicitly requests resetting a deployment setting
- **THEN** the provider sends the API reset value and subsequent refresh and preview do not report a perpetual diff

#### Scenario: A setting is omitted
- **WHEN** a consumer leaves an unmanaged optional setting unspecified
- **THEN** the provider does not accidentally clear or override the remote setting

### Requirement: Safe deployment updates and replacements

Supported deployment property changes SHALL update in place. Region changes SHALL require replacement while no supported region-migration API exists. Preview SHALL identify replacement causes and any required delete-before-create ordering.

#### Scenario: Mutable deployment properties change
- **WHEN** class, reference, dashboard confirmation, logging, expiration, type, or default status changes within API constraints
- **THEN** the provider uses the existing deployment's update API rather than replacing it

#### Scenario: Region changes
- **WHEN** the desired region differs from a managed deployment's region
- **THEN** preview identifies region as a replacement cause before any mutation occurs

#### Scenario: A default deployment must be replaced
- **WHEN** replacement would conflict with a unique default or reference
- **THEN** the provider uses documented safe ordering or rejects the conflict instead of silently creating a conflicting object

### Requirement: Explicit deployment transfer

Moving a deployment between projects SHALL be an in-place update only with explicit transfer consent and supported same-team destinations. A transfer SHALL retain deployment identity and refresh its project association; cross-team moves SHALL fail without deletion.

#### Scenario: Transfer consent is missing
- **WHEN** the desired project changes without explicit transfer consent
- **THEN** validation rejects the move without transferring or replacing the deployment

#### Scenario: A supported transfer is requested
- **WHEN** a same-team project move is explicitly authorized and the caller has sufficient permissions
- **THEN** the provider calls the transfer endpoint, retains the deployment ID, and reads the new project association

### Requirement: Authoritative refresh and import

Project and cloud deployment resources SHALL support documented import IDs and authoritative reads. Confirmed missing resources SHALL be removed from refreshed state; forbidden access and transient failures SHALL remain errors. Reads SHALL reconstruct valid inputs without claiming ownership of unrelated settings.

#### Scenario: An existing deployment is imported
- **WHEN** a user imports a cloud deployment by its documented deployment-name ID
- **THEN** refresh reconstructs its supported settings and the generated program can reach a no-change preview

#### Scenario: A managed project was deleted externally
- **WHEN** a read conclusively reports that the project no longer exists
- **THEN** refreshed state reports the resource as missing

### Requirement: Mutation-free previews and convergent updates

Preview, input validation, and diff evaluation SHALL NOT mutate Convex. Unknown dependency values SHALL remain unknown instead of triggering invalid requests. Reapplying unchanged desired state SHALL not perform writes.

#### Scenario: The project ID is unknown during preview
- **WHEN** a deployment depends on a project that has not yet been created
- **THEN** preview succeeds with unknown computed outputs and performs no deployment creation request

#### Scenario: The program is applied twice
- **WHEN** the second apply has the same desired state and no remote drift
- **THEN** the second apply performs no resource mutations

### Requirement: Idempotent and cascade-aware deletion

Deletion SHALL succeed for confirmed already-missing resources, preserve access failures as errors, and document Convex soft-deletion and recovery windows. Project deletion documentation SHALL warn that Convex also deletes deployments not individually owned by the stack.

#### Scenario: A child is already absent
- **WHEN** a parent deletion or an external action has already removed a managed deployment
- **THEN** deployment deletion succeeds without misreporting an access error as absence

#### Scenario: A project contains unmanaged deployments
- **WHEN** a consumer reviews project deletion behavior
- **THEN** documentation explains the remote cascade and recommends Pulumi protection for valuable infrastructure
