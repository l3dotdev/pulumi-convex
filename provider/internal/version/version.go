// Package version holds provider identity shared by the plugin and tooling.
package version

const Name = "convex"

// Version is overridden by release builds using -ldflags. The scaffold's version
// is retained until publication history and the first release are confirmed.
var Version = "1.0.0"
