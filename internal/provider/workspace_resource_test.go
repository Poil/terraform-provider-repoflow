package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestWorkspaceResource(t *testing.T) {
	mock := newMockRepoflow(t)

	config := func(name string) string {
		return mock.providerConfig() + fmt.Sprintf(`
resource "repoflow_workspace" "test" {
  name = %q
}
`, name)
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		CheckDestroy:             checkMockEmpty(mock),
		Steps: []resource.TestStep{
			// Create and Read
			{
				Config: config("one"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("repoflow_workspace.test", "name", "one"),
					resource.TestMatchResourceAttr("repoflow_workspace.test", "id", regexp.MustCompile(`^ws-\d+$`)),
				),
			},
			// Import
			{
				ResourceName:      "repoflow_workspace.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			// Renaming replaces the workspace
			{
				Config: config("two"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("repoflow_workspace.test", plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("repoflow_workspace.test", "name", "two"),
					func(*terraform.State) error {
						if n := mock.WorkspaceCount(); n != 1 {
							return fmt.Errorf("expected 1 workspace in RepoFlow, got %d", n)
						}
						return nil
					},
				),
			},
		},
	})
}

func TestWorkspaceResource_AlreadyExists(t *testing.T) {
	mock := newMockRepoflow(t)
	mock.AddWorkspace("taken")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: mock.providerConfig() + `
resource "repoflow_workspace" "test" {
  name = "taken"
}
`,
				ExpectError: regexp.MustCompile(`workspace already exists`),
			},
		},
	})
}

// checkMockEmpty checks that every object created by Terraform was deleted.
func checkMockEmpty(mock *mockRepoflow) resource.TestCheckFunc {
	return func(*terraform.State) error {
		if n := mock.WorkspaceCount(); n != 0 {
			return fmt.Errorf("%d workspace(s) left in RepoFlow after destroy", n)
		}
		if n := mock.RepositoryCount(); n != 0 {
			return fmt.Errorf("%d repository(ies) left in RepoFlow after destroy", n)
		}
		return nil
	}
}
