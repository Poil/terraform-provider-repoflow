package provider

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// testProtoV6ProviderFactories instantiates the provider in-process for the
// Terraform CLI run by the test framework.
var testProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"repoflow": providerserver.NewProtocol6WithError(New("test")()),
}

func TestProvider_MissingConfiguration(t *testing.T) {
	t.Setenv("REPOFLOW_BASE_URL", "")
	t.Setenv("REPOFLOW_API_KEY", "")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
provider "repoflow" {}

data "repoflow_workspace" "test" {
  name = "test"
}
`,
				ExpectError: regexp.MustCompile(`base_url must be set`),
			},
			{
				Config: `
provider "repoflow" {
  base_url = "http://127.0.0.1:1"
}

data "repoflow_workspace" "test" {
  name = "test"
}
`,
				ExpectError: regexp.MustCompile(`api_key must be set`),
			},
		},
	})
}

func TestProvider_ConfigurationFromEnvironment(t *testing.T) {
	mock := newMockRepoflow(t)
	ws := mock.AddWorkspace("from-env")

	t.Setenv("REPOFLOW_BASE_URL", mock.URL())
	t.Setenv("REPOFLOW_API_KEY", mockAPIKey)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
data "repoflow_workspace" "test" {
  name = "from-env"
}
`,
				Check: resource.TestCheckResourceAttr("data.repoflow_workspace.test", "id", ws.Id),
			},
		},
	})
}

func TestProvider_InvalidAPIKey(t *testing.T) {
	mock := newMockRepoflow(t)
	mock.AddWorkspace("test")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
provider "repoflow" {
  base_url = "` + mock.URL() + `"
  api_key  = "wrong-token"
}

data "repoflow_workspace" "test" {
  name = "test"
}
`,
				ExpectError: regexp.MustCompile(`unauthorized`),
			},
		},
	})
}
