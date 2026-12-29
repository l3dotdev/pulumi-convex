import { queryGeneric } from "convex/server";
import { v } from "convex/values";

// A schema-free bootstrap function uses the public generic wrapper so this
// checkout compiles before its first generated server bindings exist.
export const version = queryGeneric({
  args: {},
  returns: v.string(),
  handler: async () => "workspace-one",
});
