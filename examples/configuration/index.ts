import * as pulumi from "@pulumi/pulumi";
import {
  CustomDomain,
  DefaultEnvironmentVariable,
  Deployment,
  DeploymentType,
  Project,
  Provider,
  RequestDestination,
} from "@l3dev/pulumi-convex";

const config = new pulumi.Config();
const accessToken = config.requireSecret("accessToken");
const teamId = config.require("teamId");
const defaultValue = config.requireSecret("defaultValue");
const hostname = config.get("domain");
const projectImportId = config.get("projectImportId");
const variableImportId = config.get("defaultVariableImportId");
const backendImportName = config.get("deploymentImportName");
const domainImportId = config.get("domainImportId");
if (domainImportId && !hostname) {
  throw new Error("domain is required when domainImportId is supplied");
}

const provider = new Provider("convex", {
  accessToken,
  teamId,
  endpoint: config.get("endpoint"),
  insecureDevelopment: config.getBoolean("insecureDevelopment") ?? false,
});
const protect = config.getBoolean("protect") ?? true;
const projectOptions: pulumi.CustomResourceOptions = { provider, protect };
if (projectImportId) projectOptions.import = projectImportId;
const project = new Project(
  "configuration-project",
  { name: config.get("projectName") ?? "Pulumi configuration example" },
  projectOptions,
);

const variableOptions: pulumi.CustomResourceOptions = { provider, protect };
if (variableImportId) variableOptions.import = variableImportId;
const defaultVariable = new DefaultEnvironmentVariable(
  "production-default",
  {
    projectId: project.id,
    deploymentType: DeploymentType.Production,
    name: "EXAMPLE_API_TOKEN",
    value: defaultValue,
    applyToExistingDeployments:
      config.getBoolean("applyToExistingDeployments") ?? false,
  },
  variableOptions,
);

const deploymentOptions: pulumi.CustomResourceOptions = {
  provider,
  protect,
  // Install the default before creating the future deployment that inherits it.
  dependsOn: [defaultVariable],
};
if (backendImportName) deploymentOptions.import = backendImportName;
const backend = new Deployment(
  "configuration-backend",
  {
    projectId: project.id,
    deploymentType: DeploymentType.Production,
    reference: "configuration",
    isDefault: false,
    region: "aws-eu-west-1",
  },
  deploymentOptions,
);

let attachment: CustomDomain | undefined;
if (hostname) {
  const domainOptions: pulumi.CustomResourceOptions = { provider, protect };
  if (domainImportId) domainOptions.import = domainImportId;
  attachment = new CustomDomain(
    "api-hostname",
    {
      deploymentName: backend.name,
      requestDestination: RequestDestination.ConvexCloud,
      domain: hostname,
    },
    domainOptions,
  );
}

export const projectId = project.id;
export const defaultVariableId = defaultVariable.id;
export const deploymentUrl = backend.deploymentUrl;
export const domainAttachmentId = attachment?.id;
export const domainVerified = attachment?.verified;
