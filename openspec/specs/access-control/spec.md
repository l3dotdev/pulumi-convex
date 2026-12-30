# access-control Specification

## Purpose

Manage Convex access credentials and custom roles with explicit ownership, secret handling, rotation, import limitations, and least-surprise deletion behavior.

## Requirements

### Requirement: Managed credential lifecycle

Deploy keys, preview deploy keys, personal access tokens, and team access tokens SHALL expose independently owned lifecycle resources where API behavior is verified. Unsupported credential edits SHALL replace the credential rather than claim an in-place update.

#### Scenario: A deployment-scoped key is created
- **WHEN** a supported non-OAuth credential creates an independently owned deploy key
- **THEN** the resource records its scope and verified identity and returns its secret as a secret output

#### Scenario: Credential permissions change
- **WHEN** a key's permissions or expiry change and no update endpoint exists
- **THEN** preview plans a credential replacement with documented ordering

### Requirement: One-time secret preservation

Secrets returned only at creation SHALL remain secret in state and SHALL be preserved across refresh when already known. Metadata-only imports SHALL report unavailable secret outputs without fabricating values, silently rotating credentials, or failing solely because the secret cannot be read back.

#### Scenario: A created key is refreshed
- **WHEN** the list endpoint returns metadata but omits the key secret
- **THEN** refresh preserves the secret already held in encrypted Pulumi state

#### Scenario: An existing token is imported
- **WHEN** a token is imported using its documented non-secret identity
- **THEN** the resource exposes verified metadata and documents that its original secret is unavailable

### Requirement: Unambiguous credential identity and deletion

Credential resources SHALL use documented scoped import identities and verified deletion selectors. If a remote delete API accepts a name or secret rather than its listed stable ID, the provider SHALL prove a name selector is unambiguous or refuse deletion without affecting another credential.

#### Scenario: Duplicate token names exist
- **WHEN** an imported token can be deleted only by a name shared with another token
- **THEN** deletion fails with a safe remediation diagnostic instead of guessing which token to revoke

#### Scenario: A listed token ID is not a supported delete selector
- **WHEN** a token is imported using listed metadata
- **THEN** the provider resolves a verified supported selector rather than blindly sending the listed ID to the delete endpoint

### Requirement: Explicit credential rotation

Managed credentials SHALL provide an explicit rotation trigger. Rotation SHALL prefer create-before-delete when uniqueness and ownership allow it, and shall document cases requiring destructive ordering. Unchanged triggers SHALL not create additional credentials.

#### Scenario: Rotation is requested
- **WHEN** a consumer changes the credential's rotation trigger
- **THEN** preview shows replacement and apply follows the verified rotation ordering

#### Scenario: A rotation trigger is unchanged
- **WHEN** the same program is applied again without credential drift
- **THEN** the provider does not mint a new secret

### Requirement: OAuth ownership restrictions

The provider SHALL NOT treat OAuth-derived deploy keys as independently owned credentials when Convex reuses the caller's OAuth token. Managed key creation SHALL require a verified credential context; unknown or incompatible ownership SHALL fail safely before creation or revocation.

#### Scenario: OAuth credentials would be reused
- **WHEN** managed deploy-key creation is requested using an OAuth context that reuses the caller's token
- **THEN** the provider rejects independent lifecycle ownership and explains the restriction

#### Scenario: Ownership cannot be established
- **WHEN** the credential context is insufficient to distinguish an owned token from a reused caller token
- **THEN** managed key creation requests explicit supported credential context instead of assuming revocation is safe

### Requirement: Provider credential protection

The provider SHALL reject a managed token operation that would revoke its currently configured authentication credential when that identity can be established. Documentation SHALL prohibit managing the bootstrap credential as a disposable child and explain member-scoped token visibility.

#### Scenario: The active provider token is targeted
- **WHEN** deletion resolves to the token currently authenticating the provider
- **THEN** the provider fails before revocation with a bootstrap-credential diagnostic

#### Scenario: A token is invisible to the current member
- **WHEN** a token cannot be authoritatively identified because listing is member-scoped
- **THEN** the provider does not infer global absence or delete a same-named visible token

### Requirement: Verified token-creation contracts

Managed token resources SHALL require verified creation responses, secret extraction, metadata correlation, and deletion behavior. An incomplete OpenAPI response SHALL NOT justify inventing a secret or assuming a creation request had no effect.

#### Scenario: Token creation returns an unexpected response
- **WHEN** a team-token creation response cannot be decoded using the verified contract
- **THEN** the provider reports the uncertain outcome without an automatic second create or a fabricated secret

### Requirement: Custom role reconciliation

Custom roles SHALL support verified creation, paginated reads, import, updates, and deletion using stable role identity. Permission statements SHALL retain their allow/deny, action, and resource meaning without expanding privileges during normalization.

#### Scenario: A role's statements change
- **WHEN** a consumer updates a custom role's permission statements
- **THEN** the provider updates the existing role and preserves its stable identity

#### Scenario: The target role is on a later page
- **WHEN** import or refresh looks up a role outside the first list page
- **THEN** the provider locates the role before deciding whether it exists

### Requirement: In-use role deletion is not escalated

A role deletion rejected because the role is in use SHALL fail with an actionable diagnostic. The provider SHALL NOT silently detach members, change their permissions, or retry by escalating privileges.

#### Scenario: A role is assigned to team members
- **WHEN** Convex rejects deletion with a role-in-use error
- **THEN** deletion reports that assignments must be changed explicitly and leaves the members untouched
