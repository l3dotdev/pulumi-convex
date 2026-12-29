import * as pulumi from "@pulumi/pulumi";
import {
  CredentialContext,
  DeployKey,
  Deployment,
  DeploymentType,
  ExpirationMode,
  PersonalAccessToken,
  PreviewDeployKey,
  Project,
  Provider,
  TeamAccessToken,
} from "@l3dev/pulumi-convex";

const config = new pulumi.Config();
// Bootstrap authentication is always external to the disposable children.
const provider = new Provider("bootstrap", {
  accessToken: config.requireSecret("accessToken"),
  credentialContext: CredentialContext.PersonalAccessToken,
  teamId: config.require("teamId"),
  endpoint: config.get("endpoint"),
  insecureDevelopment: config.getBoolean("insecureDevelopment") ?? false,
});
const protect = config.getBoolean("protect") ?? true;
const rotationTrigger = config.get("rotationTrigger");
// An explicit timestamp avoids silently rotating on wall-clock changes.
const expiration = {
  mode: ExpirationMode.At,
  at: config.requireNumber("expiresAt"),
};
const existingProject = config.get("projectId");
const existingDeployment = config.get("deploymentName");
if (Boolean(existingProject) !== Boolean(existingDeployment)) {
  throw new Error("projectId and deploymentName must be supplied together");
}
let projectId: pulumi.Input<string>;
let deploymentName: pulumi.Input<string>;
if (existingProject && existingDeployment) {
  projectId = existingProject;
  deploymentName = existingDeployment;
} else {
  const project = new Project(
    "credential-project",
    { name: "Pulumi credential rotation example" },
    { provider, protect },
  );
  const backend = new Deployment(
    "credential-backend",
    {
      projectId: project.id,
      deploymentType: DeploymentType.Production,
      reference: "credentials",
      isDefault: false,
    },
    { provider, protect },
  );
  projectId = project.id;
  deploymentName = backend.name;
}

function options(prefix: string): pulumi.CustomResourceOptions {
  const id = config.get(`${prefix}ImportId`);
  if (id && !config.get(`${prefix}Name`)) {
    throw new Error(`${prefix}Name must match metadata when importing`);
  }
  const result: pulumi.CustomResourceOptions = { provider, protect };
  if (id) result.import = id;
  return result;
}
const deployKey = new DeployKey(
  "backend-key",
  {
    deploymentName,
    allowedActions: ["deployment:deploy"],
    expiration,
    rotationTrigger,
    name: config.get("deployKeyName"),
  },
  options("deployKey"),
);
const previewKey = new PreviewDeployKey(
  "preview-provisioning-key",
  {
    projectId,
    expiration,
    rotationTrigger,
    name: config.get("previewKeyName"),
  },
  options("previewKey"),
);
// Account/team-wide credentials require deliberate additional opt-ins.
const personalToken = config.getBoolean("createPersonalToken")
  ? new PersonalAccessToken(
      "personal-child",
      { expiration, rotationTrigger, name: config.get("personalTokenName") },
      options("personalToken"),
    )
  : undefined;
const teamToken = config.getBoolean("createTeamToken")
  ? new TeamAccessToken(
      "team-child",
      {
        teamId: config.require("teamId"),
        expiration,
        rotationTrigger,
        name: config.get("teamTokenName"),
      },
      options("teamToken"),
    )
  : undefined;

// Metadata-only imports have no usable secret. Export only metadata IDs.
export const deployKeyId = deployKey.id;
export const previewKeyId = previewKey.id;
export const personalTokenId = personalToken?.id;
export const teamTokenId = teamToken?.id;
