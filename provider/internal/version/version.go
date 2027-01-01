// Package version holds provider identity shared by the plugin and tooling.
package version

const Name = "convex"

// Version is overridden by release builds using -ldflags and kept aligned with
// the reviewed candidate version for local builds and generated SDK metadata.
var Version = "1.1.0"
