import * as pulumi from "@pulumi/pulumi";
import { CredentialContext, Provider, operations } from "@l3dev/pulumi-convex";

const config = new pulumi.Config();
const provider = new Provider("actions", {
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
// This label is an explicit decision to execute, not a credential or hash.
const executionKey = config.require("executionKey");
const action = config.require("action");

function selectedAction() {
  switch (action) {
    case "recover-project":
      return new operations.ProjectRecovery(
        "action",
        { executionKey, projectId: config.require("projectId") },
        options,
      );
    case "recover-deployment":
      return new operations.DeploymentRecovery(
        "action",
        { executionKey, deploymentName: config.require("deploymentName") },
        options,
      );
    case "invite":
      return new operations.TeamInvitation(
        "action",
        {
          executionKey,
          email: config.requireSecret("email"),
          role: config.require<operations.InvitationRole>("role"),
          customRoles: config.getObject<string[]>("customRoles"),
        },
        options,
      );
    case "cancel-invitation":
      return new operations.TeamInvitationCancellation(
        "action",
        { executionKey, email: config.requireSecret("email") },
        options,
      );
    case "change-member-role":
      return new operations.TeamMemberRoleChange(
        "action",
        {
          executionKey,
          memberId: config.require("memberId"),
          role: config.get<operations.MemberRole>("role"),
          customRoles: config.getObject<string[]>("customRoles"),
        },
        options,
      );
    case "validate-domains":
      return new operations.CustomDomainValidation(
        "action",
        { executionKey, deploymentName: config.require("deploymentName") },
        options,
      );
    case "mint-local-ai-token":
      return new operations.LocalAiGatewayToken(
        "action",
        { executionKey, deploymentName: config.require("deploymentName") },
        options,
      );
    case "restricted-team-creation":
      // Planning works; real execution always fails before any request.
      return new operations.TeamCreation(
        "action",
        {
          executionKey,
          name: config.require("teamName"),
          defaultRegion: config.require("defaultRegion"),
          acknowledgeRestrictedAccess: config.requireBoolean(
            "acknowledgeRestrictedAccess",
          ),
        },
        options,
      );
    default:
      throw new Error("Select one documented operation action explicitly.");
  }
}

const receipt = selectedAction();
export const receiptId = receipt.id;
export const outcome = receipt.outcome;
// Do not export ephemeral tokens as permanent application integration settings.
export const shortLivedToken =
  receipt instanceof operations.LocalAiGatewayToken ? receipt.token : undefined;
