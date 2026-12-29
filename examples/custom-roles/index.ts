import * as pulumi from "@pulumi/pulumi";
import {
  CredentialContext,
  CustomRole,
  Provider,
  RoleEffect,
} from "@l3dev/pulumi-convex";

const config = new pulumi.Config();
const provider = new Provider("bootstrap", {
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
const importId = config.get("roleImportId");
if (importId) options.import = importId;
const selector = config.require("resource");
const role = new CustomRole(
  "metadata-reader",
  {
    name: config.get("roleName") ?? "Metadata reader",
    description: config.get("description"),
    statements: [
      {
        effect: RoleEffect.Allow,
        actions: ["project:view", "deployment:view"],
        resource: selector,
      },
      {
        effect: RoleEffect.Deny,
        actions: ["deployment:data:write"],
        resource: selector,
      },
    ],
  },
  options,
);

// This defines a role only; no member is assigned or invited.
export const roleId = role.id;
export const metadataId = role.roleId;
