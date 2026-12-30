# management-operations Specification

## Purpose

Expose management discovery and non-CRUD Convex actions without allowing previews, refreshes, or ordinary data lookups to perform unintended mutations.

## Requirements

### Requirement: Complete read-only discovery surface

The package SHALL expose typed functions for every GET operation in its pinned Management API contract, including project/deployment selectors, tags, regions, classes, local and deleted objects, keys, tokens, domains, members, invitations, audit events, default variables, and custom roles.

#### Scenario: A project is selected by slug
- **WHEN** a consumer supplies a team ID or slug and project slug
- **THEN** the corresponding query calls the documented slug-based lookup rather than requiring a project resource

#### Scenario: A filtered audit page is requested
- **WHEN** a consumer supplies supported time bounds, filters, and cursor
- **THEN** the function preserves those parameters and returns the page and available continuation information

### Requirement: Validated query selectors

Query functions SHALL validate selector combinations and pagination bounds according to the verified API contract. Cloud/local deployment variants SHALL remain distinguishable, and failed or forbidden queries SHALL not return fabricated empty success results.

#### Scenario: Conflicting deployment selectors are supplied
- **WHEN** a query uses a selector combination forbidden by the verified API contract
- **THEN** validation reports the conflicting inputs before issuing the lookup

#### Scenario: Local deployments are listed
- **WHEN** the API returns local deployment records
- **THEN** the result retains their local kind and local-specific metadata

### Requirement: Explicit operation resources

Recovery, invitation creation/cancellation, member-role changes, domain revalidation, short-lived JWT minting, and restricted team creation SHALL use operation resources with explicit execution keys. They SHALL NOT be exposed as ordinary mutating query functions.

#### Scenario: An action is previewed
- **WHEN** a program declares a new recovery operation with an execution key
- **THEN** preview shows the intended operation and makes no recovery request

#### Scenario: A read function is evaluated
- **WHEN** a consumer invokes a discovery function during preview
- **THEN** it performs only reads and does not execute a management action

### Requirement: Predictable operation receipt lifecycle

Operation resources SHALL execute once per successfully checkpointed input/execution-key combination. Refresh SHALL read or preserve receipts without repeating actions; changing inputs or execution keys SHALL explicitly plan re-execution. Deleting or importing a receipt SHALL not execute or reverse an action.

#### Scenario: A completed invitation operation is refreshed
- **WHEN** the invitation has since been accepted and disappeared from pending invitations
- **THEN** refresh preserves the completed receipt rather than sending another invitation

#### Scenario: An operation receipt is removed
- **WHEN** a user deletes a role-change or recovery operation resource from the program
- **THEN** only its receipt is removed and no inverse remote action is performed

#### Scenario: An execution key changes
- **WHEN** a consumer explicitly changes the execution key
- **THEN** preview identifies a new execution and apply performs the requested action

### Requirement: Honest uncertain-outcome reporting

Operation resources SHALL NOT promise exactly-once remote effects. Ambiguous failures SHALL not be automatically replayed; diagnostics and any persisted receipt SHALL identify an uncertain outcome and explain how to inspect remote state before intentionally retrying.

#### Scenario: A mutation response is lost
- **WHEN** the action might have succeeded but the provider cannot confirm the response
- **THEN** the provider reports uncertainty without issuing a second action request

### Requirement: Recovery preserves API limitations

Project and deployment recovery operations SHALL identify the target and verify outcomes through supported reads where possible. They SHALL document the seven-day recovery window and deployment-recovery limitations without silently recreating unavailable domains, expiration, or default status.

#### Scenario: A deployment is recovered
- **WHEN** Convex restores a deleted deployment without custom domains or expiration
- **THEN** the receipt and documentation do not claim that the old domains or expiration were restored

#### Scenario: Recovery is no longer available
- **WHEN** Convex rejects recovery outside its recovery window
- **THEN** the operation returns the actual recovery limitation rather than creating an unrelated replacement deployment

### Requirement: Explicit invitation and member-role changes

Invitation and member-role operations SHALL validate built-in role and custom-role exclusivity, surface required PAT access, and avoid implying membership deletion or automatic permission rollback that the API does not provide.

#### Scenario: A custom-role invitation is invalid
- **WHEN** an invitation requests the custom role without a nonempty custom-role list
- **THEN** validation fails without sending an invitation

#### Scenario: An incompatible token is used
- **WHEN** a team token attempts a PAT-only member operation
- **THEN** the operation reports the credential requirement without falling back to another identity

### Requirement: Short-lived token semantics

JWT-minting operations SHALL return secret token outputs and document their short lifetime. Preview and refresh SHALL not mint tokens, and replay SHALL require explicit new execution intent rather than treating the token as continuously renewed infrastructure.

#### Scenario: A minting receipt is refreshed after expiry
- **WHEN** a previously minted token has expired
- **THEN** refresh does not silently mint another token and documentation directs the caller to request a new execution

### Requirement: Restricted team creation is not team CRUD

Team creation SHALL be identified as an approved-integration-only operation requiring explicit restricted-access acknowledgment and a verified request/authentication contract. The package SHALL NOT invent general team read, update, deletion, or rollback behavior.

#### Scenario: Restricted access is not acknowledged
- **WHEN** a program declares team creation without explicit acknowledgment
- **THEN** validation fails before the creation request

#### Scenario: An integration is not authorized
- **WHEN** Convex rejects a team-creation request for lack of integration approval
- **THEN** the provider reports that restriction without attempting undocumented endpoints
