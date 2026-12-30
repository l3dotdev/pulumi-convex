package code

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func snapshotHasFile(snapshot Snapshot, name string) bool {
	return slices.ContainsFunc(snapshot.Files, func(file SourceFile) bool { return file.Path == name })
}

func TestSnapshotDefaultFunctionsDirectory(t *testing.T) {
	for _, test := range []struct {
		name, config, manifest, directory string
	}{
		{name: "missing config", directory: "convex"},
		{name: "missing functions", config: `{}`, directory: "convex"},
		{name: "custom directory", config: `{"functions":"src/backend"}`, directory: "src/backend"},
		{name: "relative trailing slash", config: `{"functions":"./src/backend/"}`, directory: "src/backend"},
		{name: "literal not glob", config: `{"functions":"src/backend [v1]{raw}"}`, directory: "src/backend [v1]{raw}"},
		{name: "application root", config: `{"functions":"./"}`, directory: "."},
		{name: "CRA dependency without config", manifest: `{"dependencies":{"convex":"1.52.0","react-scripts":"5.0.1"}}`, directory: "src/convex"},
		{name: "CRA devDependency without config", manifest: `{"dependencies":{"convex":"1.52.0"},"devDependencies":{"react-scripts":"5.0.1"}}`, directory: "src/convex"},
		{name: "CRA with config uses normal default", config: `{}`, manifest: `{"dependencies":{"convex":"1.52.0","react-scripts":"5.0.1"}}`, directory: "convex"},
	} {
		t.Run(test.name, func(t *testing.T) {
			workspace, settings := captureFixture(t)
			config := filepath.Join(workspace.Application, "convex.json")
			if test.config == "" {
				if err := os.Remove(config); err != nil {
					t.Fatal(err)
				}
			} else {
				writeFixture(t, config, test.config)
			}
			if test.manifest != "" {
				writeFixture(t, filepath.Join(workspace.Application, "package.json"), test.manifest)
			}
			// Ancestor configuration must never select the app's functions path.
			writeFixture(t, filepath.Join(workspace.Root, "convex.json"), `{"functions":"wrong"}`)
			file := filepath.Join(test.directory, "nested", "query.ts")
			writeFixture(t, filepath.Join(workspace.Application, file), "tracked")
			other := filepath.Join(test.directory+"-other", "query.ts")
			writeFixture(t, filepath.Join(workspace.Application, other), "untracked")
			snapshot, err := Capture(workspace, Sources{}, settings)
			if err != nil {
				t.Fatal(err)
			}
			if !snapshotHasFile(snapshot, "apps/backend/"+filepath.ToSlash(file)) {
				t.Fatal("configured/default functions directory was not captured")
			}
			if test.directory != "." && snapshotHasFile(snapshot, "apps/backend/"+filepath.ToSlash(other)) {
				t.Fatal("functions directory matched a sibling prefix")
			}
		})
	}
}

func TestSnapshotCustomFunctionsChangesExclusionsAndExplicitOverrides(t *testing.T) {
	workspace, settings := captureFixture(t)
	config := filepath.Join(workspace.Application, "convex.json")
	writeFixture(t, config, `{"functions":"src/backend"}`)
	function := filepath.Join(workspace.Application, "src", "backend", "query.ts")
	writeFixture(t, function, "first")
	before, err := Capture(workspace, Sources{}, settings)
	if err != nil {
		t.Fatal(err)
	}
	if snapshotHasFile(before, "apps/backend/convex/functions.ts") {
		t.Fatal("custom functions directory retained the hardcoded default")
	}
	empty, err := Capture(workspace, Sources{Includes: []string{}}, settings)
	if err != nil || empty.ReleaseFingerprint != before.ReleaseFingerprint {
		t.Fatal("empty includes did not retain automatic functions selection", err)
	}
	for _, name := range []string{"_generated/api.ts", ".env.local", ".cache/build", "dist/bundle.js"} {
		writeFixture(t, filepath.Join(workspace.Application, "src", "backend", filepath.FromSlash(name)), "excluded")
	}
	writeFixture(t, filepath.Join(workspace.Application, "convex", "functions.ts"), "outside custom source")
	stable, err := Capture(workspace, Sources{}, settings)
	if err != nil || stable.ReleaseFingerprint != before.ReleaseFingerprint {
		t.Fatal("excluded/generated or old default sources triggered a release", err)
	}
	writeFixture(t, function, "second")
	after, err := Capture(workspace, Sources{}, settings)
	if err != nil || before.SourceFingerprint == after.SourceFingerprint || before.ReleaseFingerprint == after.ReleaseFingerprint {
		t.Fatal("custom functions change did not update source and release fingerprints", err)
	}
	explicit, err := Capture(workspace, Sources{Includes: []string{"convex/**"}}, settings)
	if err != nil || !snapshotHasFile(explicit, "apps/backend/convex/functions.ts") ||
		snapshotHasFile(explicit, "apps/backend/src/backend/query.ts") || !snapshotHasFile(explicit, "apps/backend/convex.json") {
		t.Fatal("explicit includes did not replace the default while preserving required config", err)
	}
	excluded, err := Capture(workspace, Sources{Excludes: []string{"src/backend/query.ts"}}, settings)
	if err != nil || snapshotHasFile(excluded, "apps/backend/src/backend/query.ts") {
		t.Fatal("explicit excludes did not apply to the default functions directory", err)
	}
	writeFixture(t, config, `{"functions":"convex/"}`)
	switched, err := Capture(workspace, Sources{}, settings)
	if err != nil || !snapshotHasFile(switched, "apps/backend/convex/functions.ts") ||
		snapshotHasFile(switched, "apps/backend/src/backend/query.ts") || switched.ReleaseFingerprint == after.ReleaseFingerprint {
		t.Fatal("config path change did not switch the captured source tree", err)
	}
}

func TestSnapshotRejectsInvalidFunctionsConfigWithoutEchoingContents(t *testing.T) {
	for _, config := range []string{
		`{not-json`, `null`, `[]`, `"config"`, `{"functions":null}`, `{"functions":42}`,
		`{"functions":true}`, `{"functions":[]}`, `{"functions":{}}`, `{"functions":""}`,
		`{"functions":"../secret-sentinel"}`, `{"functions":"src/../../secret-sentinel"}`,
		`{"functions":"/secret-sentinel"}`, `{"functions":"C:/secret-sentinel"}`,
		`{"functions":"src\\secret-sentinel"}`, `{"functions":"src/\u0000secret-sentinel"}`,
		`{"functions":"node_modules/secret-sentinel"}`, `{"functions":"src/_generated"}`,
		`{"functions":".env.secret-sentinel"}`, `{"functions":"src/dist"}`,
	} {
		t.Run(config, func(t *testing.T) {
			workspace, settings := captureFixture(t)
			writeFixture(t, filepath.Join(workspace.Application, "convex.json"), config)
			if _, err := Capture(workspace, Sources{}, settings); err == nil || strings.Contains(err.Error(), "secret-sentinel") {
				t.Fatal("invalid config accepted or echoed into diagnostics", err)
			}
		})
	}
	// JSON escaping must not turn glob characters into wildcard semantics.
	config, err := json.Marshal(map[string]string{"functions": "literal*?[]{}"})
	if err != nil {
		t.Fatal(err)
	}
	directory, err := defaultFunctionsDirectory(config, nil)
	if err != nil || directory != "literal*?[]{}" {
		t.Fatal("functions directory was treated as a source glob", err)
	}
}

func captureFixture(t *testing.T) (Workspace, ReleaseSettings) {
	t.Helper()
	root, app := installedWorkspace(t)
	writeFixture(t, filepath.Join(app, "convex", "schema.ts"), "export default {};\n")
	writeFixture(t, filepath.Join(app, "convex", "functions.ts"), "export const value = 1;\n")
	writeFixture(t, filepath.Join(app, "convex.json"), `{"functions":"convex/"}`)
	writeFixture(t, filepath.Join(app, "tsconfig.json"), `{"compilerOptions":{"strict":true}}`)
	writeFixture(t, filepath.Join(root, "package.json"), `{"name":"workspace","private":true}`)
	writeFixture(t, filepath.Join(root, "pnpm-workspace.yaml"), "packages:\n  - apps/*\n  - packages/*\n")
	workspace, err := ResolveWorkspace(app, root)
	if err != nil {
		t.Fatal(err)
	}
	return workspace, ReleaseSettings{DeploymentName: "cloud", Typecheck: "enable", Codegen: true}
}

func TestSnapshotDeterministicFilesConfigsAndNonLoopingExclusions(t *testing.T) {
	workspace, settings := captureFixture(t)
	first, err := Capture(workspace, Sources{}, settings)
	if err != nil || len(first.SourceFingerprint) != 64 || len(first.ReleaseFingerprint) != 64 {
		t.Fatalf("capture failed: %v", err)
	}
	names := make([]string, 0, len(first.Files))
	for _, file := range first.Files {
		if strings.Contains(file.Path, "\\") || filepath.IsAbs(file.Path) {
			t.Fatal("snapshot paths not platform-neutral workspace-relative names")
		}
		names = append(names, file.Path)
	}
	if !slices.IsSorted(names) || !slices.Contains(names, "apps/backend/convex/schema.ts") || !slices.Contains(names, "pnpm-lock.yaml") ||
		!slices.Contains(names, "package.json") || !slices.Contains(names, "apps/backend/tsconfig.json") {
		t.Fatal("source/configuration tracking boundary lost")
	}
	for _, name := range []string{".env", ".env.local", "convex/.env.production", "convex/_generated/api.ts", "node_modules/ignored/index.js", ".git/config", ".cache/build", "convex/dist/bundle.js"} {
		writeFixture(t, filepath.Join(workspace.Application, filepath.FromSlash(name)), "untracked-secret-or-generated-content")
	}
	second, err := Capture(workspace, Sources{}, settings)
	if err != nil || first.SourceFingerprint != second.SourceFingerprint || first.ReleaseFingerprint != second.ReleaseFingerprint {
		t.Fatal("generated/cache/dependency/secret files caused a fingerprint loop")
	}
	// Inputs are content snapshots, independent of directory creation order.
	writeFixture(t, filepath.Join(workspace.Application, "convex", "z.ts"), "z")
	writeFixture(t, filepath.Join(workspace.Application, "convex", "a.ts"), "a")
	third, err := Capture(workspace, Sources{}, settings)
	if err != nil || third.SourceFingerprint == first.SourceFingerprint {
		t.Fatal("declared new source not tracked")
	}
	if err := os.Remove(filepath.Join(workspace.Application, "convex", "z.ts")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(workspace.Application, "convex", "a.ts")); err != nil {
		t.Fatal(err)
	}
	fourth, err := Capture(workspace, Sources{}, settings)
	if err != nil || fourth.SourceFingerprint != first.SourceFingerprint {
		t.Fatal("snapshot depends on prior directory enumeration/write order")
	}
}

func TestSnapshotTracksEachReleaseInputAndNotPreviewOrCredentials(t *testing.T) {
	for _, target := range []string{"convex/functions.ts", "convex/schema.ts", "convex.json", "tsconfig.json", "package.json", "../../package.json", "../../pnpm-lock.yaml", "../../pnpm-workspace.yaml"} {
		t.Run(target, func(t *testing.T) {
			workspace, settings := captureFixture(t)
			before, err := Capture(workspace, Sources{}, settings)
			if err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(workspace.Application, filepath.FromSlash(target))
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			writeFixture(t, file, string(data)+"\n")
			after, err := Capture(workspace, Sources{}, settings)
			if err != nil || before.SourceFingerprint == after.SourceFingerprint || before.ReleaseFingerprint == after.ReleaseFingerprint {
				t.Fatal("source/config/lock change not tracked")
			}
		})
	}
	workspace, settings := captureFixture(t)
	before, err := Capture(workspace, Sources{}, settings)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []ReleaseSettings{
		{DeploymentName: "other", Typecheck: "enable", Codegen: true},
		{DeploymentName: "cloud", Typecheck: "disable", Codegen: true},
		{DeploymentName: "cloud", Typecheck: "enable", Codegen: false},
		{DeploymentName: "cloud", Typecheck: "enable", Codegen: true, AuditMessage: "reviewed"},
		{DeploymentName: "cloud", Typecheck: "enable", Codegen: true, RedeployTrigger: "deliberate"},
		{DeploymentName: "cloud", Typecheck: "enable", Codegen: true, AllowDeletingLargeIndexes: true},
		{DeploymentName: "cloud", Typecheck: "enable", Codegen: true, AllowUnstagingSchema: true},
	} {
		after, err := Capture(workspace, Sources{}, change)
		if err != nil || before.SourceFingerprint != after.SourceFingerprint || before.ReleaseFingerprint == after.ReleaseFingerprint {
			t.Fatal("effective release settings not separately tracked")
		}
	}
	workspace.CLIVersion = "future-verified-version"
	after, err := Capture(workspace, Sources{}, settings)
	if err != nil || after.SourceFingerprint == before.SourceFingerprint {
		t.Fatal("resolved CLI version not tracked")
	}
	// Ambient credential rotation cannot enter either public digest. Explicit
	// credential/environment/preview inputs are deliberately absent from this
	// public-only settings type.
	workspace.CLIVersion = BaselineCLIVersion
	t.Setenv("CONVEX_DEPLOY_KEY", "rotated-secret-sentinel")
	stable, err := Capture(workspace, Sources{}, settings)
	if err != nil || stable.ReleaseFingerprint != before.ReleaseFingerprint {
		t.Fatal("ambient credential rotation changed the public release digest")
	}
}

func TestSnapshotDeclaredMonorepoRootsPatternsAndScope(t *testing.T) {
	workspace, settings := captureFixture(t)
	writeFixture(t, filepath.Join(workspace.Root, "packages", "shared", "package.json"), `{"name":"shared"}`)
	writeFixture(t, filepath.Join(workspace.Root, "packages", "shared", "index.ts"), "export const shared = 1;\n")
	writeFixture(t, filepath.Join(workspace.Application, "convex", "functions.test.ts"), "// excluded test")
	sources := Sources{Includes: []string{"convex/**"}, Excludes: []string{"convex/**/*.test.ts"}, AdditionalPaths: []string{"packages/shared"}}
	before, err := Capture(workspace, sources, settings)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range before.Files {
		if strings.HasSuffix(file.Path, ".test.ts") {
			t.Fatal("declared source exclusion ignored")
		}
	}
	writeFixture(t, filepath.Join(workspace.Root, "packages", "shared", "index.ts"), "export const shared = 2;\n")
	after, err := Capture(workspace, sources, settings)
	if err != nil || before.SourceFingerprint == after.SourceFingerprint {
		t.Fatal("declared imported workspace package source not tracked")
	}
	for _, invalid := range []Sources{
		{Includes: []string{"../outside/**"}}, {Includes: []string{`convex\**`}}, {Excludes: []string{"[abc]"}}, {AdditionalPaths: []string{"../outside"}},
		{AdditionalPaths: []string{"/absolute"}}, {AdditionalPaths: []string{"missing"}},
	} {
		if _, err := Capture(workspace, invalid, settings); err == nil {
			t.Fatal("unsafe/ambiguous source boundary accepted")
		}
	}
	// Configuration cannot be omitted accidentally by a narrow source glob.
	narrow, err := Capture(workspace, Sources{Includes: []string{"convex/schema.ts"}, Excludes: []string{"package.json"}}, settings)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, file := range narrow.Files {
		if file.Path == "apps/backend/package.json" {
			found = true
		}
	}
	if !found {
		t.Fatal("source patterns suppressed effective manifest tracking")
	}
}

func TestSnapshotDeclaredSourceLinkBoundariesAndCycles(t *testing.T) {
	workspace, settings := captureFixture(t)
	shared := filepath.Join(workspace.Root, "packages", "shared")
	writeFixture(t, filepath.Join(shared, "index.ts"), "export const shared = 1;\n")
	linkDirectory(t, shared, filepath.Join(workspace.Application, "convex", "shared"))
	if _, err := Capture(workspace, Sources{}, settings); err == nil {
		t.Fatal("undeclared imported workspace link accepted")
	}
	snapshot, err := Capture(workspace, Sources{AdditionalPaths: []string{"packages/shared"}}, settings)
	if err != nil || len(snapshot.Links) != 1 || snapshot.Links[0].Target != "packages/shared" {
		real, _ := filepath.EvalSymlinks(filepath.Join(workspace.Application, "convex", "shared"))
		t.Fatalf("declared source link routing not tracked: %v; real=%q shared=%q", err, real, shared)
	}
	linkDirectory(t, workspace.Application, filepath.Join(shared, "cycle"))
	if _, err := Capture(workspace, Sources{AdditionalPaths: []string{"packages/shared"}}, settings); err == nil {
		t.Fatal("source cycle accepted")
	}
}

func TestSourceGlobSemanticsAndSnapshotValidation(t *testing.T) {
	patterns, err := compilePatterns([]string{"convex/**/*.ts", "src/?.ts"})
	if err != nil || !matches(patterns, "convex/root.ts") || !matches(patterns, "convex/nested/a.ts") || !matches(patterns, "src/a.ts") ||
		matches(patterns, "src/ab.ts") || matches(patterns, "../convex/root.ts") {
		t.Fatal("portable source glob semantics changed")
	}
	workspace, settings := captureFixture(t)
	if _, err := Capture(Workspace{}, Sources{}, settings); err == nil {
		t.Fatal("unresolved workspace captured")
	}
	settings.Typecheck = "try"
	if _, err := Capture(workspace, Sources{}, settings); err == nil {
		t.Fatal("unverified release settings accepted")
	}
}
