# Resource identities

All integer IDs are canonical **nonnegative decimal int64 strings**, from `0` up to
`9223372036854775807`. No sign, whitespace, leading zero, exponent, or fractional
form is accepted. IDs never pass through JavaScript numbers. Timestamp outputs
must separately fit JavaScript's exact integer range.
`0` itself is valid; padded alternatives such as `00` are not.

Composite IDs use:

```text
v1/<kind>/<percent-escaped-component>/...
```

Each component uses canonical Go `url.PathEscape` encoding (uppercase percent
escapes, UTF-8, spaces as `%20`, slashes as `%2F`). Decode rejects alternative
spellings, malformed escaping, control characters, invalid UTF-8, missing/extra
components, and unknown versions/kinds. Each decoded component is limited to
4096 bytes, and the complete ID to 16384 bytes.

| Resource                   | Identity form                                                       |
| -------------------------- | ------------------------------------------------------------------- |
| Project                    | Decimal project ID                                                  |
| Deployment                 | Cloud deployment name (no composite codec)                          |
| CustomDomain               | `v1/domain/<deployment>/<convexCloud-or-convexSite>/<domain>`       |
| DefaultEnvironmentVariable | `v1/default-variable/<project-id>/<dev-prod-preview-custom>/<name>` |
| DeployKey                  | `v1/deploy-key/<deployment>/<token-metadata-id>`                    |
| PreviewDeployKey           | `v1/preview-key/<project-id>/<token-metadata-id>`                   |
| PersonalAccessToken        | Decimal token metadata ID                                           |
| TeamAccessToken            | `v1/team-token/<team-id>/<token-metadata-id>`                       |
| CustomRole                 | `v1/custom-role/<team-id>/<role-id>`                                |

Names in the table are metadata selectors, never secret variable values or key
material. Credential tuple positions accept only integer metadata IDs. Never put
bearer tokens, deploy key values, or environment-variable values into an ID.
An import ID does not prove deletion rights, ownership, or read visibility.

CodeDeployment and operation receipts do not support import: remote metadata
cannot reconstruct their local source or historical execution evidence.
Project, Deployment, CustomDomain, and DefaultEnvironmentVariable have
implemented import/lifecycle engine tests. DeployKey and PreviewDeployKey also
have metadata-only import and lifecycle protocol tests: their one-time secret
outputs remain absent on import. PersonalAccessToken and TeamAccessToken have
user/member-scoped metadata-only import protocol and engine coverage. CustomRole
has paginated scoped import and lifecycle protocol and engine coverage. Its
separately gated acceptance case has not been live-run.
