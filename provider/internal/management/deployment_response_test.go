package management

import (
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
)

const cloudDeploymentJSON = `{"id":123,"name":"calm-cow-456","createTime":100,"deploymentType":"prod","projectId":1,"region":"aws-eu-west-1","isDefault":true,"reference":"production","deploymentUrl":"https://calm-cow-456.eu-west-1.convex.cloud","class":"standard","kind":"cloud"}`
const localDeploymentJSON = `{"name":"local-fixture","createTime":100,"deploymentType":"dev","projectId":1,"creator":2,"port":3210,"deviceName":"fixture","isActive":true,"kind":"local"}`

func TestDeploymentResponseDiscriminatorsAndRequiredFields(t *testing.T) {
	t.Parallel()
	key := "GET /deployments/{deployment_name}"
	for _, body := range []string{cloudDeploymentJSON, localDeploymentJSON} {
		response := fixtureResponse(t, 200, body)
		_, err := Decode[api.PlatformDeploymentResponse](key, response, nil)
		_ = response.Body.Close()
		if err != nil {
			t.Fatalf("declared deployment variant rejected: %v", err)
		}
	}
	for _, body := range []string{
		`{}`, `{"kind":"cloud"}`, `{"kind":"unknown"}`,
		strings.Replace(cloudDeploymentJSON, `"id":123,`, "", 1),
		strings.Replace(cloudDeploymentJSON, `"kind":"cloud"`, `"kind":"local"`, 1),
		strings.Replace(cloudDeploymentJSON, `"kind":"cloud"`, `"kind":"sentinel-secret"`, 1),
		strings.Replace(cloudDeploymentJSON, `"isDefault":true`, `"isDefault":"sentinel-secret"`, 1),
	} {
		response := fixtureResponse(t, 200, body)
		_, err := Decode[api.PlatformDeploymentResponse](key, response, nil)
		_ = response.Body.Close()
		assertFailure(t, err, Contract, false)
		if strings.Contains(err.Error(), "sentinel-secret") {
			t.Fatal("invalid union variant leaked raw data")
		}
	}
}
