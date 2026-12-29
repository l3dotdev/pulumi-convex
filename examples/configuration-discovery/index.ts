import * as pulumi from "@pulumi/pulumi";
import * as convex from "@l3dev/pulumi-convex";

const config = new pulumi.Config();
const provider = new convex.Provider("management", {
  accessToken: config.requireSecret("accessToken"),
  teamId: config.require("teamId"),
  endpoint: config.get("endpoint"),
  insecureDevelopment: config.getBoolean("insecureDevelopment") ?? false,
});
// Personal-token listing requires PAT access; token_details is not a universal
// PAT introspection API. Select its team/project credential independently.
const detailsProvider = new convex.Provider("details", {
  accessToken: config.requireSecret("detailsAccessToken"),
  endpoint: config.get("detailsEndpoint") ?? config.get("endpoint"),
  insecureDevelopment: config.getBoolean("insecureDevelopment") ?? false,
});
const options = { provider };
const detailsOptions = { provider: detailsProvider };
const projectId = config.require("projectId");
const deploymentName = config.require("deploymentName");

export const keysPromise = convex.listDeployKeys({ deploymentName }, options);
export const keysOutput = convex.listDeployKeysOutput(
  { deploymentName: pulumi.output(deploymentName) },
  options,
);
export const previewKeysPromise = convex.listPreviewDeployKeys(
  { projectId, includeManaged: true },
  options,
);
export const previewKeysOutput = convex.listPreviewDeployKeysOutput(
  { projectId: pulumi.output(projectId), includeManaged: true },
  options,
);
export const personalTokensPromise = convex.listPersonalAccessTokens(
  { limit: 10 },
  options,
);
export const personalTokensOutput = convex.listPersonalAccessTokensOutput(
  { limit: 10 },
  options,
);
export const teamTokensPromise = convex.listTeamAccessTokens(
  { limit: 10 },
  options,
);
export const teamTokensOutput = convex.listTeamAccessTokensOutput(
  { limit: 10 },
  options,
);
export const detailsPromise = convex.getTokenDetails({}, detailsOptions);
export const detailsOutput = convex.getTokenDetailsOutput(detailsOptions);
export const domainsPromise = convex.listCustomDomains(
  { deploymentName },
  options,
);
export const domainsOutput = convex.listCustomDomainsOutput(
  { deploymentName: pulumi.output(deploymentName) },
  options,
);
// Plain invokes unwrap secret markers in the Pulumi JavaScript runtime.
// Always rewrap a Promise result that carries values before use or export.
export const defaultsPromise = pulumi.secret(
  convex.listDefaultEnvironmentVariables({ projectId }, options),
);
export const defaultsOutput = convex.listDefaultEnvironmentVariablesOutput(
  { projectId: pulumi.output(projectId) },
  options,
);
export const rolesPromise = convex.listCustomRoles({ limit: 10 }, options);
export const rolesOutput = convex.listCustomRolesOutput({ limit: 10 }, options);

export const membersPromise = pulumi.secret(
  convex.listTeamMembers({}, options),
);
export const membersOutput = convex.listTeamMembersOutput({}, options);
export const invitationsPromise = pulumi.secret(
  convex.listPendingTeamInvites({}, options),
);
export const invitationsOutput = convex.listPendingTeamInvitesOutput(
  {},
  options,
);
const auditWindow = {
  from: config.requireNumber("auditFrom"),
  to: config.requireNumber("auditTo"),
  limit: 10,
};
export const auditPromise = pulumi.secret(
  convex.listAuditLogEvents(auditWindow, options),
);
export const auditOutput = convex.listAuditLogEventsOutput(
  auditWindow,
  options,
);
