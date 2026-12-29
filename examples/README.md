# Examples

Runnable TypeScript examples belong in subdirectories of this directory and
consume `@l3dev/pulumi-convex` from `sdk/nodejs/` during development.

Current examples:

- `project-deployment/`: explicit provider, protected ownership, regional URL,
  and deployment default status.
- `configuration/`: secret per-type defaults, propagation consent, custom-domain
  attachment without DNS ownership, and standard resource import options.
- `credential-rotation/`: independent bootstrap PAT, generated/fixed child names,
  explicit rotation, optional account/team tokens, and metadata-only imports.
- `custom-roles/`: protected role definitions with exact allow/deny rules,
  supported import, and no implicit membership assignments.
- `discovery/`: read-only project/deployment queries, explicit provider routing,
  ordinary/Output forms, one-page results, and cloud/local metadata.
- `configuration-discovery/`: metadata-only key/token queries, independent
  token-details provider, secret defaults, domain metadata, and custom roles.
- `operations/`: one explicitly selected recovery, membership, validation or
  local-token action with a reviewed execution key; restricted team creation
  stays disabled.
- `code-deployment/`: explicit infrastructure/key/code graph, installed workspace,
  tracked sources, both preview policies and initial unknown-key skips.
- `code-workspace/`: separately installed pinned tiny backend consumed by the
  code example; it is not a Pulumi stack.

All compile against the generated public SDK and have real-engine fixture
previews (or pinned CLI compilation for the backend-only workspace).
Examples contain no real credentials and never run live deployments as part of
ordinary verification.
