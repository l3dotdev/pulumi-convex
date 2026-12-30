package code

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const maxSnapshotBytes = 128 << 20

type Sources struct {
	// Includes/excludes are application-relative, slash-separated globs.
	// AdditionalPaths are literal workspace-relative file/directory roots.
	Includes        []string `pulumi:"includes,optional"`
	Excludes        []string `pulumi:"excludes,optional"`
	AdditionalPaths []string `pulumi:"additionalPaths,optional"`
}

// ReleaseSettings intentionally excludes credentials, application secret
// environment and preview-only policy. Never put those values in a public hash.
type ReleaseSettings struct {
	DeploymentName            string
	Typecheck                 string
	Codegen                   bool
	AuditMessage              string
	RedeployTrigger           string
	AllowDeletingLargeIndexes bool
	AllowUnstagingSchema      bool
}

type SourceFile struct {
	Path  string
	Bytes []byte
}

type SourceLink struct {
	Path      string
	Target    string
	Directory bool
}

type Snapshot struct {
	Files              []SourceFile
	Links              []SourceLink
	SourceFingerprint  string
	ReleaseFingerprint string
}

// Capture reads only explicitly declared workspace inputs. It neither runs the
// CLI nor changes the checkout. Byte contents are transient staging data, not
// provider state or diagnostic output.
func Capture(workspace Workspace, sources Sources, settings ReleaseSettings) (Snapshot, error) {
	return CaptureContext(context.Background(), workspace, sources, settings)
}

func CaptureContext(ctx context.Context, workspace Workspace, sources Sources, settings ReleaseSettings) (Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	if settings.Typecheck != "enable" && settings.Typecheck != "disable" {
		return Snapshot{}, errors.New("typecheck must be enable or disable")
	}
	if len(settings.AuditMessage) > 1024 || strings.ContainsAny(settings.AuditMessage, "\r\n\x00") {
		return Snapshot{}, errors.New("audit message must be a non-secret single-line label of at most 1024 bytes")
	}
	if workspace.Root == "" || workspace.Application == "" || workspace.CLIVersion == "" || !within(workspace.Root, workspace.Application) {
		return Snapshot{}, errors.New("source capture requires resolved workspace prerequisites")
	}
	includePatterns, err := compilePatterns(sources.Includes)
	if err != nil {
		return Snapshot{}, err
	}
	excludePatterns, err := compilePatterns(sources.Excludes)
	if err != nil {
		return Snapshot{}, err
	}
	type root struct {
		logical, real string
		app           bool
	}
	roots := []root{{logical: workspace.Application, real: workspace.Application, app: true}}
	for _, name := range sources.AdditionalPaths {
		if !canonicalRelative(name) {
			return Snapshot{}, errors.New("additional source paths must be canonical workspace-relative paths without traversal")
		}
		logical := filepath.Join(workspace.Root, filepath.FromSlash(name))
		real, err := realPath(logical)
		if err != nil || !within(workspace.Root, real) {
			return Snapshot{}, errors.New("additional source path must exist inside the declared workspace")
		}
		roots = append(roots, root{logical: logical, real: real})
	}
	allowed := func(real string) bool {
		for _, root := range roots {
			if within(root.real, real) {
				return true
			}
		}
		return false
	}
	files := map[string][]byte{}
	links := map[string]SourceLink{}
	total := 0
	recordLink := func(logical, real string, directory bool) error {
		if !isPathLink(logical) {
			return nil
		}
		name, err := filepath.Rel(workspace.Root, logical)
		if err != nil {
			return errors.New("cannot identify declared source link")
		}
		target, err := filepath.Rel(workspace.Root, real)
		if err != nil {
			return errors.New("cannot identify declared source link target")
		}
		links[filepath.ToSlash(name)] = SourceLink{Path: filepath.ToSlash(name), Target: filepath.ToSlash(target), Directory: directory}
		return nil
	}
	add := func(logical, real string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		relative, err := filepath.Rel(workspace.Root, logical)
		if err != nil || !within(workspace.Root, logical) || !within(workspace.Root, real) {
			return errors.New("source file escapes the declared workspace")
		}
		name := filepath.ToSlash(relative)
		realRelative, err := filepath.Rel(workspace.Root, real)
		if err != nil || excludedPath(name) || excludedPath(filepath.ToSlash(realRelative)) {
			return errors.New("declared source resolves to an excluded secret/generated/dependency path")
		}
		if _, exists := files[name]; exists {
			return nil
		}
		info, err := os.Stat(real)
		if err != nil || !info.Mode().IsRegular() || info.Size() > maxSnapshotBytes {
			return errors.New("source must be a readable regular file within the snapshot size limit")
		}
		data, err := os.ReadFile(real)
		if err != nil || len(data) > maxSnapshotBytes-total {
			return errors.New("source snapshot exceeds 128 MiB or a declared file cannot be read")
		}
		files[name], total = data, total+len(data)
		return recordLink(logical, real, false)
	}
	// Capture configuration before selecting default sources so the functions
	// path is derived from the same bounded, validated bytes we hash and stage.
	// Required effective configuration is tracked even with explicit globs.
	for cursor := workspace.Application; ; cursor = filepath.Dir(cursor) {
		children, err := os.ReadDir(cursor)
		if err != nil {
			return Snapshot{}, errors.New("cannot inspect workspace configuration")
		}
		for _, child := range children {
			name := child.Name()
			required := name == "package.json" || name == "pnpm-lock.yaml" || name == "pnpm-workspace.yaml" || name == "convex.json" || (strings.HasPrefix(name, "tsconfig") && strings.HasSuffix(name, ".json"))
			if required && !child.IsDir() {
				logical := filepath.Join(cursor, name)
				real, err := realPath(logical)
				if err != nil || !within(workspace.Root, real) {
					return Snapshot{}, errors.New("workspace configuration escapes the declared root")
				}
				if err := add(logical, real); err != nil {
					return Snapshot{}, err
				}
			}
		}
		if cursor == workspace.Root {
			break
		}
	}
	functionsDirectory := ""
	if len(sources.Includes) == 0 {
		appRelative, err := filepath.Rel(workspace.Root, workspace.Application)
		if err != nil {
			return Snapshot{}, errors.New("cannot resolve application configuration path")
		}
		config := files[filepath.ToSlash(filepath.Join(appRelative, "convex.json"))]
		manifest := files[filepath.ToSlash(filepath.Join(appRelative, "package.json"))]
		functionsDirectory, err = defaultFunctionsDirectory(config, manifest)
		if err != nil {
			return Snapshot{}, err
		}
	}
	var visit func(logical string, root root, active map[string]bool) error
	visit = func(logical string, root root, active map[string]bool) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		relative, err := filepath.Rel(workspace.Root, logical)
		if err != nil {
			return errors.New("cannot resolve relative source path")
		}
		name := filepath.ToSlash(relative)
		if excludedPath(name) {
			return nil
		}
		appRelative, err := filepath.Rel(workspace.Application, logical)
		if err != nil {
			return errors.New("cannot resolve application source path")
		}
		appName := filepath.ToSlash(appRelative)
		if matches(excludePatterns, appName) {
			return nil
		}
		real, err := realPath(logical)
		if err != nil || !within(workspace.Root, real) || !allowed(real) {
			return errors.New("source link escapes declared source roots; declare imported workspace sources explicitly")
		}
		realRelative, err := filepath.Rel(workspace.Root, real)
		if err != nil || excludedPath(filepath.ToSlash(realRelative)) {
			return errors.New("source link resolves to excluded secret/generated/dependency input")
		}
		info, err := os.Stat(real)
		if err != nil {
			return errors.New("cannot inspect declared source input")
		}
		if info.IsDir() {
			if err := recordLink(logical, real, true); err != nil {
				return err
			}
			if active[real] {
				return errors.New("declared source links contain a directory cycle")
			}
			active[real] = true
			defer delete(active, real)
			children, err := os.ReadDir(real)
			if err != nil {
				return errors.New("cannot enumerate declared source directory")
			}
			for _, child := range children {
				if err := visit(filepath.Join(logical, child.Name()), root, active); err != nil {
					return err
				}
			}
			return nil
		}
		// The CLI's functions setting is a literal directory, not a glob.
		if !root.app || matches(includePatterns, appName) || functionsDirectory == "." ||
			(functionsDirectory != "" && strings.HasPrefix(appName, functionsDirectory+"/")) {
			return add(logical, real)
		}
		return nil
	}
	for _, root := range roots {
		if err := visit(root.logical, root, map[string]bool{}); err != nil {
			return Snapshot{}, err
		}
	}
	result := Snapshot{Files: make([]SourceFile, 0, len(files))}
	for name, data := range files {
		result.Files = append(result.Files, SourceFile{Path: name, Bytes: data})
	}
	slices.SortFunc(result.Files, func(a, b SourceFile) int { return strings.Compare(a.Path, b.Path) })
	for _, link := range links {
		result.Links = append(result.Links, link)
	}
	slices.SortFunc(result.Links, func(a, b SourceLink) int { return strings.Compare(a.Path, b.Path) })
	hash := sha256.New()
	// Frame every path and byte string with its length; file boundaries cannot
	// alias a concatenation. Path separators and ordering are platform-neutral.
	frame := func(data []byte) {
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(data)))
		_, _ = hash.Write(size[:])
		_, _ = hash.Write(data)
	}
	frame([]byte("convex-source-v1"))
	frame([]byte(workspace.CLIVersion))
	for _, file := range result.Files {
		frame([]byte(file.Path))
		frame(file.Bytes)
	}
	for _, link := range result.Links {
		frame([]byte(link.Path))
		frame([]byte(link.Target))
		if link.Directory {
			frame([]byte("directory-link"))
		} else {
			frame([]byte("file-link"))
		}
	}
	result.SourceFingerprint = hex.EncodeToString(hash.Sum(nil))
	hash.Reset()
	frame([]byte("convex-release-v1"))
	frame([]byte(result.SourceFingerprint))
	effective, err := json.Marshal(settings)
	if err != nil {
		return Snapshot{}, errors.New("cannot encode effective release settings")
	}
	frame(effective)
	result.ReleaseFingerprint = hex.EncodeToString(hash.Sum(nil))
	return result, nil
}

// Match the pinned CLI's readProjectConfig defaults without running it. Only
// the application's config selects sources; ancestor configs remain tracked.
func defaultFunctionsDirectory(config, manifest []byte) (string, error) {
	directory := "convex"
	if config == nil {
		var pkg packageManifest
		if err := json.Unmarshal(manifest, &pkg); err != nil {
			return "", errors.New("cannot parse application package.json for default functions directory")
		}
		_, dependency := pkg.Dependencies["react-scripts"]
		_, devDependency := pkg.DevDependencies["react-scripts"]
		if dependency || devDependency {
			directory = "src/convex"
		}
	} else {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(config, &fields); err != nil || fields == nil {
			return "", errors.New("convex.json must contain a valid JSON object")
		}
		if value, exists := fields["functions"]; exists {
			var configured *string
			if err := json.Unmarshal(value, &configured); err != nil || configured == nil || *configured == "" {
				return "", errors.New("convex.json functions must be a nonempty directory string")
			}
			directory = *configured
		}
	}
	if strings.ContainsAny(directory, "\\:\x00") || strings.HasPrefix(directory, "/") {
		return "", errors.New("convex.json functions must be a slash-separated application-relative directory")
	}
	directory = path.Clean(directory)
	if directory == ".." || strings.HasPrefix(directory, "../") || excludedPath(directory) {
		return "", errors.New("convex.json functions must stay inside the application and outside excluded secret/generated/dependency paths")
	}
	return directory, nil
}

func excludedPath(value string) bool {
	for _, part := range strings.Split(value, "/") {
		if part == ".git" || part == "node_modules" || part == "_generated" || part == ".cache" || part == ".convex" ||
			part == "coverage" || part == "dist" || part == ".env" || strings.HasPrefix(part, ".env.") {
			return true
		}
	}
	return false
}

func canonicalRelative(value string) bool {
	return value != "" && value != "." && !strings.ContainsAny(value, "\\:\x00") && !strings.HasPrefix(value, "/") &&
		path.Clean(value) == value && value != ".." && !strings.HasPrefix(value, "../")
}

func compilePatterns(patterns []string) ([]*regexp.Regexp, error) {
	result := make([]*regexp.Regexp, 0, len(patterns))
	for _, pattern := range patterns {
		if !canonicalRelative(pattern) || strings.ContainsAny(pattern, "[]{}") {
			return nil, errors.New("source patterns must be canonical slash-relative globs using only *, ** and ? wildcards")
		}
		var builder strings.Builder
		builder.WriteString("^")
		for i := 0; i < len(pattern); i++ {
			switch pattern[i] {
			case '*':
				if i+1 < len(pattern) && pattern[i+1] == '*' {
					i++
					if i+1 < len(pattern) && pattern[i+1] == '/' {
						i++
						builder.WriteString("(?:.*/)?")
					} else {
						builder.WriteString(".*")
					}
				} else {
					builder.WriteString("[^/]*")
				}
			case '?':
				builder.WriteString("[^/]")
			default:
				builder.WriteString(regexp.QuoteMeta(string(pattern[i])))
			}
		}
		builder.WriteString("$")
		compiled, err := regexp.Compile(builder.String())
		if err != nil {
			return nil, errors.New("invalid declared source pattern")
		}
		result = append(result, compiled)
	}
	return result, nil
}

func matches(patterns []*regexp.Regexp, name string) bool {
	for _, pattern := range patterns {
		if pattern.MatchString(name) {
			return true
		}
	}
	return false
}
