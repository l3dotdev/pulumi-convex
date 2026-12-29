package code

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/management"
)

func TestTargetSpecificRoutingRejectsProvisioningMismatchAndAmbientKeys(t *testing.T) {
	for _, kind := range []string{"dev", "prod", "preview", "custom"} {
		value := kind + ":cloud|explicit-secret"
		credential, err := ParseDeployCredential("cloud", value)
		if err != nil || credential.name != "cloud" || credential.kind != kind || strings.Contains(fmt.Sprintf("%v %#v", credential, credential), "explicit-secret") {
			t.Fatal("deployment-specific routing/secret-safe formatting failed")
		}
	}
	for _, value := range []string{"", "opaque", "project:team:project|secret", "preview:team:project|secret", "prod:other|secret",
		"prod:cloud|", "prod:cloud|a|b", "prod:cloud|a\nb", "prod:cloud|a#b", "prod:cloud|a\"b", "unknown:cloud|secret"} {
		if _, err := ParseDeployCredential("cloud", value); err == nil || strings.Contains(err.Error(), value) && len(value) > 10 {
			t.Fatal("unsafe/mismatched key accepted or exposed")
		}
	}
	for _, name := range []string{"", ".", "..", "../cloud", "http://host", "name%2Fother", "bad name"} {
		if _, err := ParseDeployCredential(name, "prod:"+name+"|secret"); err == nil {
			t.Fatal("unsafe code deployment name accepted")
		}
	}
	t.Setenv("CONVEX_DEPLOY_KEY", "prod:cloud|ambient-secret")
	if _, err := ParseDeployCredential("cloud", ""); err == nil {
		t.Fatal("unresolved desired key fell back to ambient/stale authentication")
	}
}

func TestVerifyExactHostedCloudTargetUsesManagementReadOnly(t *testing.T) {
	for _, mode := range []string{"dev", "prod", "preview", "custom", "local", "wrong-name", "wrong-type", "self-hosted", "forbidden"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != http.MethodGet || r.URL.Path != "/v1/deployments/cloud" || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "Bearer explicit-management-token" {
					t.Error("target verification wrote or substituted deploy key for selected management authentication")
				}
				w.Header().Set("Content-Type", "application/json")
				if mode == "forbidden" {
					w.WriteHeader(http.StatusForbidden)
					_, _ = w.Write([]byte(`{"message":"secret-sentinel"}`))
					return
				}
				if mode == "local" {
					_, _ = w.Write([]byte(`{"name":"cloud","kind":"local","projectId":0,"creator":0,"createTime":0,"deploymentType":"dev","port":3210,"deviceName":"fixture","isActive":true}`))
					return
				}
				name, kind, backend := "cloud", mode, "https://cloud.eu-west-1.convex.cloud"
				switch mode {
				case "wrong-name":
					name, kind = "other", "prod"
				case "wrong-type":
					kind = "dev"
				case "self-hosted":
					kind, backend = "prod", "https://self-hosted.example.test"
				}
				_, _ = fmt.Fprintf(w, `{"id":0,"projectId":9007199254740993,"name":%q,"kind":"cloud","createTime":0,"deploymentType":%q,"reference":"fixture","isDefault":false,"region":"aws-eu-west-1","class":"s16","deploymentUrl":%q}`, name, kind, backend)
			}))
			defer server.Close()
			token, endpoint, retries := "explicit-management-token", server.URL+"/v1", 0
			client, err := management.New(management.Options{AccessToken: &token, Endpoint: &endpoint, InsecureDevelopment: true, MaxRetries: &retries})
			if err != nil {
				t.Fatal(err)
			}
			kind := mode
			if mode != "dev" && mode != "preview" && mode != "custom" {
				kind = "prod"
			}
			credential, err := ParseDeployCredential("cloud", kind+":cloud|explicit-secret")
			if err != nil {
				t.Fatal(err)
			}
			target, err := VerifyCloudTarget(t.Context(), client, credential)
			valid := mode == "dev" || mode == "prod" || mode == "preview" || mode == "custom"
			if (err == nil) != valid || calls != 1 {
				t.Fatal("target metadata verification changed scope/type policy or retried")
			}
			if valid && (target.ProjectID != "9007199254740993" || target.URL != "https://cloud.eu-west-1.convex.cloud") {
				t.Fatal("target read rounded identity or reconstructed regional URL")
			}
		})
	}
	if _, err := VerifyCloudTarget(t.Context(), nil, DeployCredential{}); err == nil {
		t.Fatal("unconfigured target verification accepted")
	}
}

func TestChildEnvironmentDropsAuthenticationOverridesSavedLoginAndCIMinting(t *testing.T) {
	root := t.TempDir()
	stage := &Staging{Root: filepath.Join(root, "private-stage")}
	if err := os.Mkdir(stage.Root, 0o700); err != nil {
		t.Fatal(err)
	}
	originalHome := filepath.Join(root, "original-home")
	writeFixture(t, filepath.Join(originalHome, ".convex", "config.json"), `{"accessToken":"saved-login-secret"}`)
	ambient := map[string]string{
		"PATH": "ambient-tools", "SystemRoot": "C:\\Windows", "LANG": "en_US.UTF-8",
		"HOME": originalHome, "USERPROFILE": originalHome, "CONVEX_DEPLOY_KEY": "ambient-secret",
		"CONVEX_OVERRIDE_ACCESS_TOKEN": "override-secret", "CONVEX_DEPLOY_CONFIG": "minting-secret",
		"CONVEX_SELF_HOSTED_URL": "http://other", "CONVEX_SELF_HOSTED_ADMIN_KEY": "selfhost-secret",
		"CONVEX_DEPLOYMENT": "prod:other", "NODE_OPTIONS": "--require malicious", "NODE_PATH": "other",
		"VERCEL_OIDC_TOKEN": "ci-secret", "ACTIONS_ID_TOKEN_REQUEST_TOKEN": "ci-secret", "HTTPS_PROXY": "http://secret@proxy",
		"NPM_TOKEN": "npm-secret", "APP_SECRET": "application-secret",
	}
	runtime := Runtime{NodeExecutable: filepath.Join(root, "runtime", "node")}
	env, err := ChildEnvironment(stage, runtime, func(key string) string { return ambient[key] })
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]string{}
	for _, item := range env {
		key, value, _ := strings.Cut(item, "=")
		values[key] = value
		if strings.Contains(value, "secret") || strings.HasPrefix(key, "CONVEX_") || key == "NODE_OPTIONS" || key == "NODE_PATH" {
			t.Fatal("child inherited authentication/target/preload/CI/environment secret")
		}
	}
	if values["HOME"] == originalHome || values["USERPROFILE"] != values["HOME"] || !within(stage.Root, values["HOME"]) || values["CI"] != "1" || values["LANG"] != "en_US.UTF-8" {
		t.Fatal("runtime essentials or isolated noninteractive home missing")
	}
	if _, err := os.Stat(filepath.Join(values["HOME"], ".convex", "config.json")); !os.IsNotExist(err) {
		t.Fatal("saved login copied into child home")
	}
	if !regularFile(filepath.Join(originalHome, ".convex", "config.json")) {
		t.Fatal("caller saved login was modified")
	}
	if _, err := ChildEnvironment(nil, runtime, os.Getenv); err == nil {
		t.Fatal("child environment allowed caller checkout execution")
	}
}
