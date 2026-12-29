import * as pulumi from "@pulumi/pulumi";
import * as convex from "@l3dev/pulumi-convex";
import { describe, expect, expectTypeOf, test } from "vitest";

const registrations: pulumi.runtime.MockResourceArgs[] = [];
const calls: pulumi.runtime.MockCallArgs[] = [];
pulumi.runtime.setMocks(
  {
    newResource: (args) => {
      registrations.push(args);
      return {
        id:
          args.id ||
          (args.type === "convex:index:Project"
            ? "9007199254740993"
            : `${args.name}-id`),
        state: {
          ...args.inputs,
          name: args.inputs.name ?? args.name,
          deployKey:
            args.inputs.deployKey ??
            pulumi.secret("mock-created-deploy-secret"),
          token: pulumi.secret("mock-ephemeral-token"),
          metadataId: "9223372036854775807",
          roleId: "9007199254740993",
          lastAppliedFingerprint: "mock-confirmed-fingerprint",
          outcome: "submitted",
        },
      };
    },
    call: (args) => {
      calls.push(args);
      if (args.token === "convex:index:listDefaultEnvironmentVariables") {
        return {
          items: [
            {
              projectId: "9007199254740993",
              name: "SECRET",
              deploymentType: "prod",
              value: pulumi.secret("mock-query-secret"),
            },
          ],
          pagination: { hasMore: false },
        };
      }
      return {
        ...args.inputs,
        projectId: "9007199254740993",
        teamId: "0",
        kind: "cloud",
        cloud: { deploymentUrl: "https://cloud.eu-west-1.convex.cloud" },
        items: [],
        pagination: { hasMore: false },
      };
    },
  },
  "consumer",
  "fixture",
  false,
);

const provider = new convex.Provider("selected-provider", {
  accessToken: pulumi.secret("mock-management-secret"),
  teamId: "0",
  credentialContext: convex.CredentialContext.PersonalAccessToken,
});
const options: pulumi.CustomResourceOptions = {
  provider,
  protect: true,
  aliases: [{ name: "previous" }],
  customTimeouts: { create: "5m" },
};

function value<T>(output: pulumi.Output<T>): Promise<T> {
  return new Promise((resolve) => output.apply(resolve));
}

describe("generated SDK consumer surface (mocks, not provider/live evidence)", () => {
  test("resource graph, standard options, exact string IDs and secret fields", async () => {
    const project = new convex.Project("project", { name: "App" }, options);
    const deployment = new convex.Deployment(
      "deployment",
      {
        projectId: project.id,
        deploymentType: convex.DeploymentType.Development,
        reference: "owned",
        isDefault: false,
        dashboardEditConfirmation: convex.BooleanSetting.Default,
      },
      { ...options, parent: project, dependsOn: [project] },
    );
    const key = new convex.DeployKey(
      "key",
      { deploymentName: "cloud" },
      options,
    );
    const variable = new convex.DefaultEnvironmentVariable(
      "variable",
      {
        projectId: project.id,
        deploymentType: convex.DeploymentType.Production,
        name: "SECRET",
        value: "mock-sensitive-default",
      },
      options,
    );
    const release = new convex.CodeDeployment(
      "release",
      {
        deploymentName: "cloud",
        deployKey: pulumi.secret("prod:cloud|mock-execution-secret"),
        workingDirectory: "/installed/app",
        workspaceRoot: "/installed",
        sources: {
          includes: ["convex/**"],
          additionalPaths: ["packages/shared"],
        },
        dryRunOnPreview: true,
        typecheck: convex.TypecheckMode.Enable,
        codegen: true,
      },
      {
        ...options,
        dependsOn: [key, variable],
        ignoreChanges: ["auditMessage"],
      },
    );
    expectTypeOf(project.id).toEqualTypeOf<pulumi.Output<string>>();
    expectTypeOf(release.lastAppliedFingerprint).toEqualTypeOf<
      pulumi.Output<string | undefined>
    >();
    expect(await value(project.id)).toBe("9007199254740993");
    expect(await pulumi.isSecret(key.deployKey)).toBe(true);
    expect(await pulumi.isSecret(variable.value)).toBe(true);
    expect(await pulumi.isSecret(release.deployKey)).toBe(true);
    expect(await value(release.lastAppliedFingerprint)).toBe(
      "mock-confirmed-fingerprint",
    );
    await value(deployment.urn);
    const record = registrations.find((entry) => entry.name === "release");
    expect(record?.type).toBe("convex:index:CodeDeployment");
    expect(record?.provider).toContain("selected-provider");
  });

  test("remaining infrastructure families and static metadata lookups are typed", async () => {
    const resources = [
      new convex.CustomDomain(
        "domain",
        {
          deploymentName: "cloud",
          domain: "api.example.test",
          requestDestination: convex.RequestDestination.ConvexCloud,
        },
        options,
      ),
      new convex.PreviewDeployKey("preview-key", { projectId: "0" }, options),
      new convex.PersonalAccessToken(
        "personal-token",
        { expiration: { mode: convex.ExpirationMode.Never } },
        options,
      ),
      new convex.TeamAccessToken("team-token", { teamId: "0" }, options),
      new convex.CustomRole(
        "role",
        {
          name: "Reader",
          statements: [
            {
              effect: convex.RoleEffect.Allow,
              actions: ["project:view"],
              resource: "project:tag=owned",
            },
          ],
        },
        options,
      ),
      convex.Project.get("imported", "9007199254740993", options),
    ];
    await Promise.all(resources.map((resource) => value(resource.urn)));
    expect(await value(resources[5]!.id)).toBe("9007199254740993");
    expect(
      registrations.some((entry) => entry.type === "convex:index:CustomRole"),
    ).toBe(true);
  });

  test("operation namespace keeps explicit receipts and sensitive outputs", async () => {
    const key = { executionKey: "reviewed-once" };
    const actions = [
      new convex.operations.ProjectRecovery(
        "recover-project",
        { ...key, projectId: "0" },
        options,
      ),
      new convex.operations.DeploymentRecovery(
        "recover-backend",
        { ...key, deploymentName: "cloud" },
        options,
      ),
      new convex.operations.TeamMemberRoleChange(
        "change-role",
        { ...key, memberId: "9007199254740993", customRoles: ["0"] },
        options,
      ),
      new convex.operations.CustomDomainValidation(
        "validate-domain",
        { ...key, deploymentName: "cloud" },
        options,
      ),
      new convex.operations.TeamCreation(
        "restricted",
        {
          ...key,
          name: "Restricted",
          defaultRegion: "aws-eu-west-1",
          acknowledgeRestrictedAccess: true,
        },
        options,
      ),
    ];
    const invitation = new convex.operations.TeamInvitation(
      "invite",
      {
        ...key,
        email: "mock-private@example.test",
        role: convex.operations.InvitationRole.Custom,
        customRoles: ["9223372036854775807"],
      },
      options,
    );
    const cancellation = new convex.operations.TeamInvitationCancellation(
      "cancel",
      { ...key, email: "mock-private@example.test" },
      options,
    );
    const secretOptions: string[] = [];
    const token = new convex.operations.LocalAiGatewayToken(
      "ephemeral",
      {
        ...key,
        deploymentName: "local",
        attribution: { functionName: "module:handler" },
      },
      {
        ...options,
        transformations: [
          ({ opts }) => {
            secretOptions.push(
              ...((opts as pulumi.CustomResourceOptions)
                .additionalSecretOutputs ?? []),
            );
            return undefined;
          },
        ],
      },
    );
    await Promise.all(actions.map((resource) => value(resource.urn)));
    expect(await pulumi.isSecret(invitation.email)).toBe(true);
    expect(await pulumi.isSecret(cancellation.email)).toBe(true);
    expect(await pulumi.isSecret(token.token)).toBe(true);
    expect(secretOptions).toContain("token");
    // Mocks do not authorize restricted team creation, receipt import, or code
    // pushes. Actual rejection/lifecycles are covered by Go protocol/engine tests.
  });

  test("ordinary and Output queries route through an explicit provider", async () => {
    const project = await convex.getProject(
      { projectId: "9007199254740993" },
      { provider },
    );
    const output = convex.getDeploymentOutput(
      { deploymentName: pulumi.output("cloud") },
      { provider },
    );
    expectTypeOf(project.projectId).toEqualTypeOf<string>();
    expectTypeOf(output).toEqualTypeOf<
      pulumi.Output<convex.GetDeploymentResult>
    >();
    expect(project.projectId).toBe("9007199254740993");
    expect((await value(output)).kind).toBe(convex.DeploymentKind.Cloud);
    const relevant = calls.filter(
      (entry) =>
        entry.token === "convex:index:getProject" ||
        entry.token === "convex:index:getDeployment",
    );
    expect(relevant.length).toBeGreaterThanOrEqual(2);
    expect(
      relevant.every((entry) => entry.provider?.includes("selected-provider")),
    ).toBe(true);
  });

  test("Promise secret caveat and Output secret propagation are explicit", async () => {
    const plain = await convex.listDefaultEnvironmentVariables(
      { projectId: "0" },
      { provider },
    );
    const wrapped = pulumi.secret(plain);
    const output = convex.listDefaultEnvironmentVariablesOutput(
      { projectId: "0" },
      { provider },
    );
    expect(plain.items[0]?.value).toBe("mock-query-secret");
    expect(await pulumi.isSecret(wrapped)).toBe(true);
    expect(await pulumi.isSecret(output)).toBe(true);
    expect((await value(output)).items[0]?.value).toBe("mock-query-secret");
  });
});
