package code

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type Staging struct {
	Root        string
	Application string
	Entrypoint  string
	Snapshot    Snapshot
}

// Stage rechecks desired plan evidence before creating a private execution copy.
// Installed dependencies are copied, not linked back to caller-owned stores.
// pnpm links are remapped only inside that copy; undeclared workspace imports
// and stores outside workspaceRoot fail rather than changing resolution.
func Stage(workspace Workspace, sources Sources, settings ReleaseSettings, expected, temporaryParent string) (_ *Staging, err error) {
	return StageContext(context.Background(), workspace, sources, settings, expected, temporaryParent)
}

func StageContext(ctx context.Context, workspace Workspace, sources Sources, settings ReleaseSettings, expected, temporaryParent string) (_ *Staging, err error) {
	snapshot, err := CaptureContext(ctx, workspace, sources, settings)
	if err != nil {
		return nil, err
	}
	if expected == "" || snapshot.ReleaseFingerprint != expected {
		return nil, errors.New("workspace/release inputs changed since the reviewed plan; replan before code deployment")
	}
	root, err := os.MkdirTemp(temporaryParent, "pulumi-convex-stage-")
	if err != nil {
		return nil, errors.New("cannot create a private isolated execution workspace")
	}
	stage := &Staging{Root: root, Snapshot: snapshot}
	defer func() {
		if err != nil {
			_ = stage.Close()
		}
	}()
	// Temporary directories can arrive through macOS /var aliases or Windows
	// short names/junctions. Use the same canonical representation as credentials
	// and dependencies before enforcing the outside-checkout boundary.
	canonicalRoot, resolveErr := realPath(root)
	if resolveErr != nil {
		return nil, errors.New("cannot resolve the private isolated execution workspace")
	}
	root, stage.Root = canonicalRoot, canonicalRoot
	if within(workspace.Root, root) {
		return nil, errors.New("temporary execution workspace must be outside workspaceRoot; use a narrower declared workspace or a separate host temporary directory")
	}
	if err := protectStagingDirectory(root); err != nil {
		return nil, errors.New("cannot restrict execution workspace access to the current user")
	}
	redirect := func(name string) string {
		for range len(snapshot.Links) + 1 {
			found := false
			for _, link := range snapshot.Links {
				if name == link.Path || (link.Directory && strings.HasPrefix(name, link.Path+"/")) {
					name = link.Target + strings.TrimPrefix(name, link.Path)
					found = true
					break
				}
			}
			if !found {
				break
			}
		}
		return name
	}
	for _, file := range snapshot.Files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := redirect(file.Path)
		target := filepath.Join(root, filepath.FromSlash(name))
		if !within(root, target) {
			return nil, errors.New("snapshot contains an unsafe staging path")
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return nil, errors.New("cannot create isolated source directories")
		}
		if err := os.WriteFile(target, file.Bytes, 0o600); err != nil {
			return nil, errors.New("cannot write isolated source snapshot")
		}
	}
	links := map[string]SourceLink{}
	for _, link := range snapshot.Links {
		links[link.Path] = link
	}
	copied := map[string]bool{}
	var copyDependency func(string) error
	copyDependency = func(logical string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		name, err := filepath.Rel(workspace.Root, logical)
		if err != nil || !within(workspace.Root, logical) {
			return errors.New("dependency layout escapes the declared workspace")
		}
		name = filepath.ToSlash(name)
		if copied[name] {
			return nil
		}
		copied[name] = true
		if excludedDependencyPath(name) {
			return nil
		}
		real, err := realPath(logical)
		if err != nil || !within(workspace.Root, real) {
			return errors.New("installed dependency stores must resolve inside workspaceRoot; external dependency graphs cannot be staged safely")
		}
		info, err := os.Stat(real)
		if err != nil {
			return errors.New("installed dependency graph cannot be inspected")
		}
		if isPathLink(logical) {
			target, err := filepath.Rel(workspace.Root, real)
			if err != nil {
				return errors.New("cannot remap installed dependency link")
			}
			target = filepath.ToSlash(target)
			if !strings.Contains("/"+target+"/", "/node_modules/") {
				// A workspace package must have its manifest in the declared
				// snapshot; do not silently copy an undeclared caller package.
				if !regularFile(filepath.Join(root, filepath.FromSlash(target), "package.json")) {
					// pnpm's shared hoist directory also links unrelated
					// workspace projects. They are outside the declared graph:
					// omit them (never route back to the checkout). Direct or
					// package-local workspace dependencies still fail closed.
					if strings.HasPrefix(name, "node_modules/.pnpm/node_modules/") {
						return nil
					}
					return errors.New("installed workspace package is undeclared; add its source root to additionalPaths before deployment")
				}
			} else if err := copyDependency(real); err != nil {
				return err
			}
			links[name] = SourceLink{Path: name, Target: target, Directory: info.IsDir()}
			return nil
		}
		target := filepath.Join(root, filepath.FromSlash(name))
		if info.IsDir() {
			if err := os.MkdirAll(target, 0o700); err != nil {
				return errors.New("cannot prepare isolated dependency directory")
			}
			children, err := os.ReadDir(real)
			if err != nil {
				return errors.New("cannot read installed dependency directory")
			}
			for _, child := range children {
				if err := copyDependency(filepath.Join(logical, child.Name())); err != nil {
					return err
				}
			}
			return nil
		}
		if !info.Mode().IsRegular() || info.Size() > maxSnapshotBytes {
			return errors.New("installed dependency must be a bounded regular file")
		}
		data, err := os.ReadFile(real)
		if err != nil {
			return errors.New("cannot copy installed dependency file")
		}
		if strings.Contains("/"+name, "/node_modules/.bin/") {
			// pnpm's Windows/shell shims can embed absolute NODE_PATH entries.
			// They must not route staged tooling back into the caller checkout.
			for _, pair := range [][2]string{{workspace.Root, root}, {filepath.ToSlash(workspace.Root), filepath.ToSlash(root)}, {strings.ReplaceAll(workspace.Root, `\`, `\\`), strings.ReplaceAll(root, `\`, `\\`)}} {
				data = bytes.ReplaceAll(data, []byte(pair[0]), []byte(pair[1]))
			}
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return errors.New("cannot prepare installed dependency parent")
		}
		if err := os.WriteFile(target, data, info.Mode().Perm()); err != nil {
			return errors.New("cannot copy installed dependency bytes")
		}
		return nil
	}
	// Include every ancestor node_modules plus package-local node_modules for
	// declared roots. No installed package manager or global store is consulted.
	dependencyRoots := []string{}
	for cursor := workspace.Application; ; cursor = filepath.Dir(cursor) {
		dependencyRoots = append(dependencyRoots, filepath.Join(cursor, "node_modules"))
		if cursor == workspace.Root {
			break
		}
	}
	for _, name := range sources.AdditionalPaths {
		logical := filepath.Join(workspace.Root, filepath.FromSlash(name))
		if info, err := os.Stat(logical); err == nil && info.IsDir() {
			dependencyRoots = append(dependencyRoots, filepath.Join(logical, "node_modules"))
		}
	}
	for _, dependency := range dependencyRoots {
		if _, err := os.Stat(dependency); os.IsNotExist(err) {
			continue
		}
		if err := copyDependency(dependency); err != nil {
			return nil, err
		}
	}
	ordered := make([]SourceLink, 0, len(links))
	for _, link := range links {
		ordered = append(ordered, link)
	}
	// Parent routing must not be traversed while constructing child links.
	slices.SortFunc(ordered, func(a, b SourceLink) int { return strings.Compare(b.Path, a.Path) })
	for _, link := range ordered {
		destination := filepath.Join(root, filepath.FromSlash(link.Path))
		target := filepath.Join(root, filepath.FromSlash(link.Target))
		if !within(root, destination) || !within(root, target) {
			return nil, errors.New("installed link remapping escaped staging")
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
			return nil, errors.New("cannot create staged link parent")
		}
		if link.Directory {
			if err := createDirectoryLink(target, destination); err != nil {
				return nil, errors.New("cannot preserve staged directory-link resolution on this host")
			}
		} else {
			if err := os.Symlink(target, destination); err != nil {
				return nil, errors.New("cannot preserve staged file symlinks on this host; no checkout execution fallback")
			}
		}
	}
	appRelative, err := filepath.Rel(workspace.Root, workspace.Application)
	if err != nil {
		return nil, errors.New("cannot identify isolated application directory")
	}
	entryRelative, err := filepath.Rel(workspace.Root, workspace.Entrypoint)
	if err != nil || !within(workspace.Root, workspace.Entrypoint) {
		return nil, errors.New("resolved CLI package is outside the declared stageable workspace")
	}
	stage.Application, stage.Entrypoint = filepath.Join(root, appRelative), filepath.Join(root, entryRelative)
	if !regularFile(stage.Entrypoint) {
		return nil, errors.New("isolated dependency graph does not contain the resolved CLI entrypoint")
	}
	// Recheck the caller snapshot after copying: a saved plan must not silently
	// deploy changing inputs. No CLI has been launched at either check.
	after, err := CaptureContext(ctx, workspace, sources, settings)
	if err != nil || after.ReleaseFingerprint != expected {
		return nil, errors.New("workspace changed during staging; replan before code deployment")
	}
	return stage, nil
}

func excludedDependencyPath(name string) bool {
	for _, part := range strings.Split(name, "/") {
		if part == ".git" || part == ".cache" || part == ".env" || strings.HasPrefix(part, ".env.") {
			return true
		}
	}
	return false
}

func (stage *Staging) Close() error {
	if stage == nil || stage.Root == "" {
		return nil
	}
	// The root is the exact provider-created private temp directory, never a
	// caller source path. RemoveAll does not traverse directory links/junctions.
	if err := os.RemoveAll(stage.Root); err != nil {
		return errors.New("cannot remove isolated execution workspace; inspect private temporary directory for leftover execution credentials")
	}
	stage.Root = ""
	return nil
}

func (stage *Staging) WithCredential(value string, use func(string) error) (err error) {
	if stage == nil || stage.Root == "" || value == "" || use == nil {
		return errors.New("temporary credentials require an active isolated workspace and explicit secret")
	}
	file, err := os.OpenFile(filepath.Join(stage.Root, ".convex-execution.env"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return errors.New("cannot create private temporary execution credential file")
	}
	name := file.Name()
	defer func() {
		if removeErr := os.Remove(name); removeErr != nil && err == nil {
			err = errors.New("temporary execution credential cleanup failed")
		}
	}()
	if strings.ContainsAny(value, "\r\n\x00") {
		_ = file.Close()
		return errors.New("execution credential must not contain line breaks or NUL")
	}
	if _, err := file.WriteString("CONVEX_DEPLOY_KEY=" + value + "\n"); err != nil {
		_ = file.Close()
		return errors.New("cannot write private temporary execution credential")
	}
	if err := file.Close(); err != nil {
		return errors.New("cannot close private temporary execution credential")
	}
	return use(name)
}
