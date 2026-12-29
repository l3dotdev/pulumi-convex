package code

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
)

type DeployCredential struct {
	name  string
	kind  string
	value string
}

func (DeployCredential) String() string   { return "<redacted deployment credential>" }
func (DeployCredential) GoString() string { return "<redacted deployment credential>" }

// ParseDeployCredential checks routing only, not remote authorization. A project
// or preview-provisioning key is never converted to a deployment-specific key.
func ParseDeployCredential(name, value string) (DeployCredential, error) {
	invalid := errors.New("code deployment requires an explicit deployment-specific dev/prod/preview/custom key matching deploymentName; project, preview-provisioning, legacy opaque, local/self-hosted and unknown keys have no fallback")
	if !validDeploymentName(name) {
		return DeployCredential{}, invalid
	}
	if strings.ContainsFunc(value, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) || strings.ContainsAny(value, "\"'`#\\") {
		return DeployCredential{}, invalid
	}
	prefix, secret, hasSecret := strings.Cut(value, "|")
	if !hasSecret || secret == "" || strings.Contains(secret, "|") {
		return DeployCredential{}, invalid
	}
	parts := strings.Split(prefix, ":")
	if len(parts) != 2 || parts[1] != name {
		return DeployCredential{}, invalid
	}
	switch parts[0] {
	case "dev", "prod", "preview", "custom":
	default:
		return DeployCredential{}, invalid
	}
	return DeployCredential{name: name, kind: parts[0], value: value}, nil
}

func validDeploymentName(name string) bool {
	return name != "" && name != "." && name != ".." && len(name) <= 256 && !strings.ContainsAny(name, "/\\%?#:|") && url.PathEscape(name) == name
}

type CloudTarget struct {
	Name           string
	DeploymentType string
	URL            string
	ProjectID      string
}

func VerifyCloudTarget(ctx context.Context, client *management.Client, credential DeployCredential) (CloudTarget, error) {
	if client == nil || credential.name == "" || credential.value == "" {
		return CloudTarget{}, errors.New("cloud verification requires configured management credentials and the explicit desired deploy key")
	}
	return readCloudTarget(ctx, client, credential.name, credential.kind)
}

func readCloudTarget(ctx context.Context, client *management.Client, name, kind string) (CloudTarget, error) {
	remote, err := management.Call[api.PlatformDeploymentResponse](ctx, client, "GET /deployments/{deployment_name}",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.PlatformGetDeployment(ctx, name)
		})
	if err != nil {
		return CloudTarget{}, err
	}
	cloud, err := remote.AsPlatformDeploymentResponse0()
	if err != nil || cloud.Kind != "cloud" || cloud.Name != name || (kind != "" && string(cloud.DeploymentType) != kind) {
		return CloudTarget{}, errors.New("cloud metadata does not match the explicit deployment name/type encoded in the desired key; no stale-state or local fallback")
	}
	backend, err := url.Parse(cloud.DeploymentURL)
	if err != nil || backend.Scheme != "https" || !strings.HasSuffix(backend.Hostname(), ".convex.cloud") || backend.User != nil ||
		backend.RawQuery != "" || backend.ForceQuery || backend.Fragment != "" || backend.RawPath != "" || (backend.Path != "" && backend.Path != "/") || backend.Port() != "" {
		return CloudTarget{}, errors.New("code deployment requires an authoritative hosted Convex HTTPS URL, not a local/self-hosted override")
	}
	project, err := identity.FormatInteger(cloud.ProjectID)
	if err != nil {
		return CloudTarget{}, err
	}
	return CloudTarget{Name: cloud.Name, DeploymentType: string(cloud.DeploymentType), URL: cloud.DeploymentURL, ProjectID: project}, nil
}

// ChildEnvironment is rebuilt rather than edited from os.Environ. Authentication,
// target overrides, Node preload flags, CI/OIDC minting inputs, proxies, saved
// login directories and arbitrary app variables are never inherited.
// Credentials are supplied separately through the stage-owned --env-file.
func ChildEnvironment(stage *Staging, runtime Runtime, lookup func(string) string) ([]string, error) {
	if stage == nil || stage.Root == "" || runtime.NodeExecutable == "" || lookup == nil {
		return nil, errors.New("child environment requires an isolated workspace and explicit runtime")
	}
	home := filepath.Join(stage.Root, ".execution-home")
	temporary := filepath.Join(stage.Root, ".execution-temp")
	for _, dir := range []string{home, temporary, filepath.Join(home, "config"), filepath.Join(home, "data"), filepath.Join(home, "cache")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, errors.New("cannot isolate CLI home/cache/temp directories")
		}
	}
	env := map[string]string{}
	for _, key := range []string{"SystemRoot", "WINDIR", "SystemDrive", "COMSPEC", "PATHEXT", "LANG", "LC_ALL", "TZ"} {
		if value := lookup(key); value != "" {
			env[key] = value
		}
	}
	env["PATH"] = filepath.Dir(runtime.NodeExecutable) + string(os.PathListSeparator) + lookup("PATH")
	env["HOME"], env["USERPROFILE"] = home, home
	env["XDG_CONFIG_HOME"], env["APPDATA"] = filepath.Join(home, "config"), filepath.Join(home, "config")
	env["LOCALAPPDATA"], env["XDG_CACHE_HOME"] = filepath.Join(home, "cache"), filepath.Join(home, "cache")
	env["XDG_DATA_HOME"] = filepath.Join(home, "data")
	env["TMPDIR"], env["TMP"], env["TEMP"] = temporary, temporary, temporary
	env["CI"], env["NO_COLOR"], env["FORCE_COLOR"] = "1", "1", "0"
	env["DO_NOT_TRACK"] = "1"
	keys := make([]string, 0, len(env))
	for key := range env {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	result := make([]string, 0, len(keys))
	for _, key := range keys {
		result = append(result, key+"="+env[key])
	}
	return result, nil
}
