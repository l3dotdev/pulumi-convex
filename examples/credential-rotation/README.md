# Create and rotate credentials

Use this example to manage deploy and preview keys with a deliberate rotation
trigger. The provider authenticates with an **independent bootstrap PAT**, never
with one of the child credentials it creates.

By default it creates protected infrastructure and two keys. Personal and team
access-token creation are separate opt-ins.

## Try it

Complete the [shared setup](../README.md#running-an-example). Use a disposable
account and team when testing credential creation: a PAT can access more than
the selected team.

From this directory:

```sh
pulumi stack init dev
pulumi config set teamId YOUR_TEAM_ID
pulumi config set --secret accessToken
pulumi config set expiresAt FUTURE_TIMESTAMP_IN_MILLISECONDS
pulumi preview
```

Choose a fixed expiration at least 30 minutes in the future. Don't recalculate
it on every run—that would continually replace credentials.

To use existing infrastructure instead, set **both** `projectId` and
`deploymentName`. Verify that they belong to the intended team/project. The
example then manages credentials only, without adopting that infrastructure.
It never deploys application code.

## Rotate a key

Change `rotationTrigger` to a new, stable label:

```sh
pulumi config set rotationTrigger rotation-2
pulumi preview
```

The preview should show replacement. Protection is enabled by default, so
explicitly review and remove protection before allowing the replacement.

With generated names, a new credential can be created before the old one is
deleted. Coordinate client handover using the new secret output before retiring
the old key; this example doesn't perform that handover for you.

Optional fixed names—`deployKeyName`, `previewKeyName`, `personalTokenName` and
`teamTokenName`—can require delete-before-create replacement and cause an outage.
An unchanged rotation trigger doesn't mint another key.

## Broader-scope tokens are opt-in

`createPersonalToken` and `createTeamToken` are false by default. Enable them
only if you intend to create those broader credentials. The example exports
metadata IDs, not secret values.

Managed deploy/preview keys reject OAuth and unknown credential contexts because
an OAuth grant can be reused instead of creating an independently revocable
child. Changing the declared context doesn't grant new permissions.

## Import a credential

Set the matching `<prefix>ImportId` and `<prefix>Name`:

| Prefix          | Import identity                             |
| --------------- | ------------------------------------------- |
| `deployKey`     | `v1/deploy-key/<deployment>/<metadata-id>`  |
| `previewKey`    | `v1/preview-key/<project-id>/<metadata-id>` |
| `personalToken` | Decimal token metadata ID                   |
| `teamToken`     | `v1/team-token/<team-id>/<metadata-id>`     |

For existing keys, also set `projectId` and `deploymentName`. Permissions,
expiration and other arguments must match. Leave `rotationTrigger` unset during
initial import; remove import settings afterward and check for a no-change
preview.

Import cannot recover a one-time secret. Deleting a metadata-only import requires
an unambiguous verified selector; invisible or duplicate names cause refusal,
not a guessed revocation. After an uncertain create, inspect Convex before
requesting another credential.

See [credential ownership](../../docs/credential-ownership.md),
[managed keys](../../docs/deploy-keys.md) and [access tokens](../../docs/access-tokens.md).
