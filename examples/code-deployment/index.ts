import * as pulumi from "@pulumi/pulumi";
import {
  CodeDeployment,
  CredentialContext,
  DeployKey,
  Deployment,
  DeploymentType,
  Project,
  Provider,
  TypecheckMode,
} from "@l3dev/pulumi-convex";

const config = new pulumi.Config();
const provider = new Provider("management", {
  accessToken: config.requireSecret("accessToken"),
  teamId: config.require("teamId"),
  credentialContext: CredentialContext.PersonalAccessToken,
  endpoint: config.get("endpoint"),
  insecureDevelopment: config.getBoolean("insecureDevelopment") ?? false,
});
const options: pulumi.CustomResourceOptions = {
  provider,
  protect: config.getBoolean("protect") ?? true,
};

const project = new Project(
  "application",
  { name: config.require("projectName") },
  options,
);
const backend = new Deployment(
  "backend",
  {
    projectId: project.id,
    deploymentType: DeploymentType.Development,
    reference: config.get("reference") ?? "workspace-example",
    isDefault: false,
  },
  options,
);
const key = new DeployKey(
  "code-key",
  {
    deploymentName: backend.name,
    allowedActions: ["deployment:deploy"],
    rotationTrigger: config.get("keyRotationTrigger"),
  },
  options,
);
const deployKey = key.deployKey.apply((value) => {
  if (!value) {
    throw new Error(
      "The owned deployment key has no usable secret; metadata-only imports cannot deploy code.",
    );
  }
  return value;
});
const release = new CodeDeployment(
  "release",
  {
    deploymentName: backend.name,
    deployKey,
    workingDirectory: config.require("workingDirectory"),
    workspaceRoot: config.get("workspaceRoot"),
    sources: {
      // Omit includes to follow convex.json's functions directory.
      additionalPaths: config.getObject<string[]>("additionalSourcePaths"),
    },
    typecheck: TypecheckMode.Enable,
    codegen: true,
    dryRunOnPreview: config.getBoolean("dryRunOnPreview") ?? false,
    redeployTrigger: config.get("redeployTrigger"),
    auditMessage: config.get("auditMessage"),
  },
  { ...options, dependsOn: [key] },
);

export const deploymentName = backend.name;
export const deploymentAddress = backend.deploymentUrl;
export const lastAppliedFingerprint = release.lastAppliedFingerprint;
export const appliedCliVersion = release.appliedCliVersion;
// No deployment/admin key or process logs are exported as ordinary values.
