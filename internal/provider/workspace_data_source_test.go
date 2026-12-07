package provider

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestWorkspaceDataSource(t *testing.T) {
	mock := newMockRepoflow(t)
	ws := mock.AddWorkspace("existing")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: mock.providerConfig() + `
data "repoflow_workspace" "test" {
  name = "existing"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.repoflow_workspace.test", "id", ws.Id),
					resource.TestCheckResourceAttr("data.repoflow_workspace.test", "name", "existing"),
				),
			},
		},
	})
}

func TestWorkspaceDataSource_NotFound(t *testing.T) {
	mock := newMockRepoflow(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: mock.providerConfig() + `
data "repoflow_workspace" "test" {
  name = "missing"
}
`,
				ExpectError: regexp.MustCompile(`workspace not found`),
			},
		},
	})
}
