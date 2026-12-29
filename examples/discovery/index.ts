import * as pulumi from "@pulumi/pulumi";
import * as convex from "@l3dev/pulumi-convex";

const config = new pulumi.Config();
const provider = new convex.Provider("management", {
  accessToken: config.requireSecret("accessToken"),
  teamId: config.require("teamId"),
  endpoint: config.get("endpoint"),
  insecureDevelopment: config.getBoolean("insecureDevelopment") ?? false,
});
const options = { provider };
const teamIdOrSlug = config.require("teamIdOrSlug");
const projectSlug = config.require("projectSlug");

// Ordinary Promise and dependency-aware Output forms both select this provider.
export const selectedProject = convex.getProjectBySlug(
  { teamIdOrSlug, projectSlug },
  options,
);
const projectId = pulumi.output(selectedProject).projectId;
export const project = convex.getProjectOutput({ projectId }, options);
export const deployment = convex.getDeploymentOutput(
  { deploymentName: config.require("deploymentName") },
  options,
);
export const defaultProduction = convex.getProjectDeploymentOutput(
  { projectId, defaultProd: true },
  options,
);
export const defaultDevelopment = convex.getProjectDeploymentBySlugOutput(
  { teamIdOrSlug, projectSlug, defaultDev: true },
  options,
);
export const projects = convex.listProjectsOutput({ limit: 10 }, options);
export const tags = convex.listProjectTags({}, options);
export const projectDeployments = convex.listProjectDeploymentsOutput(
  { projectId, includeLocal: true },
  options,
);
export const teamDeployments = convex.listTeamDeploymentsOutput(
  {
    projectId,
    limit: 10,
    sortBy: convex.DeploymentSortField.CreateTime,
    sortOrder: convex.SortOrder.Descending,
  },
  options,
);
export const localDeployments = convex.listLocalDeployments({}, options);
export const classes = convex.listDeploymentClasses({}, options);
export const regions = convex.listDeploymentRegions({}, options);
export const deletedProjects = convex.listDeletedProjects(
  { limit: 10 },
  options,
);
export const deletedDeployments = convex.listDeletedDeploymentsOutput(
  { projectId, limit: 10 },
  options,
);

// Check kind before accessing variant-specific fields. No fabricated local URL.
export const deploymentAddress = deployment.apply((result) =>
  result.kind === convex.DeploymentKind.Cloud
    ? result.cloud?.deploymentUrl
    : result.local?.port,
);
