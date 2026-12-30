# deployment-configuration Specification

## Purpose

Manage custom domains and project-level default environment variables without obscuring DNS verification, per-deployment-type ownership, or asynchronous effects on existing deployments.

## Requirements

### Requirement: Custom domain lifecycle

Custom domains SHALL be managed independently for a deployment and request destination. Their documented import identity SHALL include deployment name, destination, and domain. Domain, destination, or deployment changes SHALL require replacement.

#### Scenario: A domain is imported
- **WHEN** a user supplies a valid composite custom-domain identity
- **THEN** the provider locates the exact domain on the specified deployment and destination

#### Scenario: The destination changes
- **WHEN** a domain changes between the cloud and site destinations
- **THEN** preview plans replacement instead of pretending an unsupported in-place update exists

### Requirement: Observable asynchronous domain verification

Domain resources SHALL expose pending or verified state from authoritative API data without managing DNS records or promising immediate verification. DNS revalidation SHALL be an explicitly triggered management operation, not an automatic preview or refresh mutation.

#### Scenario: Domain creation succeeds before DNS verification
- **WHEN** the API accepts a custom domain but provides no verification time
- **THEN** the resource reports pending verification and creation does not wait indefinitely for external DNS changes

#### Scenario: DNS verification completes later
- **WHEN** refresh reads an authoritative verification time
- **THEN** the resource updates its verification outputs without recreating the domain

### Requirement: Domain ownership and safe replacement

The provider SHALL delete only its identified custom domain. Replacement ordering SHALL respect known remote uniqueness constraints, and conflicting ownership SHALL produce an actionable diagnostic instead of silently taking over another domain attachment.

#### Scenario: An unrelated domain exists
- **WHEN** the provider deletes one managed domain from a deployment with multiple domains
- **THEN** other domains remain configured

#### Scenario: A target domain attachment conflicts
- **WHEN** replacement cannot coexist with an existing attachment
- **THEN** preview identifies required destructive ordering or validation reports the conflict before an unsafe takeover

### Requirement: Per-type default environment variable ownership

A default environment variable resource SHALL own one project, deployment type, and variable name. Create and update SHALL upsert that tuple; delete SHALL remove that tuple. Value changes SHALL update in place, and identity changes SHALL require replacement.

#### Scenario: The same name applies to two types
- **WHEN** a default variable exists for both development and production and the production resource changes
- **THEN** the provider updates only the production tuple

#### Scenario: One type is deleted
- **WHEN** a default-variable resource is removed
- **THEN** deletion preserves any same-named defaults for other deployment types

### Requirement: Correct reads of coalesced default variables

Default-variable refresh and import SHALL select the requested project/type/name tuple even when list responses combine several deployment types into one entry. Default-variable values SHALL be secret inputs and outputs, including function results.

#### Scenario: A list response combines deployment types
- **WHEN** the requested tuple is present in an entry containing several deployment types
- **THEN** refresh recognizes that tuple without claiming ownership of all types in the entry

#### Scenario: Default values are listed
- **WHEN** a read function returns environment-variable values
- **THEN** returned values retain secret classification and do not appear as plaintext in preview output

### Requirement: Complete default-variable lookup

Default-variable resource lookup SHALL use exact-name and deployment-type filters and require complete results. The pinned operation exposes no continuation request control. Unexpected `hasMore: true` SHALL fail with a secret-safe diagnostic rather than inventing a cursor parameter or treating incomplete data as authoritative presence or absence.

#### Scenario: A default-variable response unexpectedly requires pagination
- **WHEN** a default-variable lookup returns `hasMore: true` but the verified operation exposes no continuation request control
- **THEN** the provider reports unsupported unexpected pagination without claiming the tuple is missing, accepting an incomplete value, or fabricating a continuation request

### Requirement: Opt-in propagation to existing deployments

Default-variable changes SHALL affect future deployments by default. Propagation to existing cloud deployments SHALL require explicit opt-in for create, update, or delete and SHALL be documented as asynchronous and potentially overwriting existing deployment values.

#### Scenario: Propagation is not requested
- **WHEN** a default variable is changed without propagation opt-in
- **THEN** the provider does not request changes to existing deployments

#### Scenario: Propagation is explicitly requested
- **WHEN** a user opts into applying a default-variable change to existing deployments
- **THEN** the provider submits the scoped asynchronous request and does not claim that every deployment has already converged

### Requirement: Configuration lifecycle convergence

Domain and default-variable resources SHALL support refresh, import, no-change reapply, and idempotent deletion. Confirmed missing entries SHALL be distinguished from incomplete pagination, forbidden reads, and transient failures.

#### Scenario: Configuration is unchanged
- **WHEN** a refreshed domain or default variable matches desired state
- **THEN** the next apply performs no configuration mutation
