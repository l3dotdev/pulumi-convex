# Read existing projects and deployments

Use this example to explore a team's projects, deployments, regions and related
metadata. It creates only a Pulumi provider object—no Convex resources are
created, updated or deleted.

## Try it

Complete the [shared setup](../README.md#running-an-example), then configure
existing resources from this directory:

```sh
pulumi stack init dev
pulumi config set --secret accessToken
pulumi config set teamId YOUR_TEAM_ID
pulumi config set teamIdOrSlug YOUR_TEAM_ID_OR_SLUG
pulumi config set projectSlug YOUR_PROJECT_SLUG
pulumi config set deploymentName YOUR_DEPLOYMENT_NAME
pulumi preview
```

Choose a project with the default production and development deployments queried
by this program. Missing resources and denied access are reported as errors,
not empty successful lookups.

**Preview makes authenticated reads** when inputs are known. Your token needs
permission for each query; listing deleted objects doesn't recover them.

## What the program demonstrates

- Ordinary Promise queries and dependency-aware Output queries, both routed
  through an explicit provider.
- String IDs, so large numeric IDs aren't rounded by JavaScript.
- Distinct cloud and local deployment results. Check `kind` before reading their
  different fields.
- One-page list results. If `pagination.hasMore` is true, use the returned cursor
  with the same scope and filters to request another page.
- Explicit default/reference selectors rather than guessing a target.

Not every listing supports cursor inputs. The SDK exposes only the controls
declared for that endpoint; this example doesn't fetch a cross-page snapshot.

See [discovery semantics](../../docs/discovery.md) for selectors, pagination and
credential requirements. This exact example has offline engine coverage, not a
claimed live verification of every query.
