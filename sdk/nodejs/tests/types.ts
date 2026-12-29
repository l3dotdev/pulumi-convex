import * as pulumi from "@pulumi/pulumi";
import * as convex from "@l3dev/pulumi-convex";

export const codeArgs = {
  deploymentName: pulumi.output("cloud"),
  deployKey: pulumi.secret("prod:cloud|type-only-secret"),
  workingDirectory: "/checked-out/app",
  sources: {
    includes: ["convex/**"],
    excludes: ["convex/**/*.test.ts"],
    additionalPaths: ["packages/shared"],
  },
  dryRunOnPreview: false,
  typecheck: convex.TypecheckMode.Enable,
  allowDeletingLargeIndexes: false,
  allowUnstagingSchema: false,
} satisfies convex.CodeDeploymentArgs;

export const invalidCodeArgs: convex.CodeDeploymentArgs = {
  ...codeArgs,
  // @ts-expect-error deployment keys cannot be numbers
  deployKey: 123,
};

export const invalidProject: convex.GetProjectArgs = {
  // @ts-expect-error public IDs are canonical decimal strings, not JS numbers
  projectId: 1,
};

export const invitationArgs = {
  executionKey: "reviewed-once",
  email: pulumi.secret("type-only@example.test"),
  role: convex.operations.InvitationRole.Custom,
  customRoles: ["0", "9223372036854775807"],
} satisfies convex.operations.TeamInvitationArgs;

export const invalidReceipt: convex.operations.CustomDomainValidationArgs = {
  deploymentName: "cloud",
  // @ts-expect-error execution intent labels cannot be booleans
  executionKey: true,
};

export const getProjectForm: typeof convex.getProject = convex.getProject;
export const getProjectOutputForm: typeof convex.getProjectOutput =
  convex.getProjectOutput;
export const staticMetadataLookup: typeof convex.Project.get =
  convex.Project.get;
// Generated static helpers exist syntactically, but code/operation import/get is
// deliberately rejected by the native provider rather than reconstructed.
export const unsupportedCodeLookupType: typeof convex.CodeDeployment.get =
  convex.CodeDeployment.get;
