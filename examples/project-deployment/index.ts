import * as pulumi from "@pulumi/pulumi";
import {
  Deployment,
  DeploymentType,
  Project,
  Provider,
} from "@l3dev/pulumi-convex";

const config = new pulumi.Config();
const provider = new Provider("convex", {
  accessToken: config.requireSecret("accessToken"),
  teamId: config.require("teamId"),
  // Fixture overrides are explicit; ordinary execution keeps HTTPS defaults.
  endpoint: config.get("endpoint"),
  insecureDevelopment: config.getBoolean("insecureDevelopment") ?? false,
});
const protect = config.getBoolean("protect") ?? true;
const project = new Project(
  "application",
  { name: "Pulumi Convex application" },
  { provider, protect },
);
const deployment = new Deployment(
  "backend",
  {
    projectId: project.id,
    deploymentType: DeploymentType.Production,
    isDefault: true,
    region: "aws-eu-west-1",
  },
  { provider, protect },
);

export const projectId = project.id;
export const deploymentName = deployment.name;
export const deploymentUrl = deployment.deploymentUrl;
export const isDefault = deployment.isDefault;
