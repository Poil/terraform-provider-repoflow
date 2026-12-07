package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Objects deleted outside Terraform are removed from the state on refresh,
// so the next plan recreates them instead of failing.
func TestResources_DeletedOutsideTerraform(t *testing.T) {
	mock := newMockRepoflow(t)

	config := mock.providerConfig() + `
resource "repoflow_workspace" "test" {
  name = "test"
}

resource "repoflow_repository" "test" {
  name            = "test-repo"
  workspace       = repoflow_workspace.test.id
  repository_type = "local"
  package_type    = "npm"
}
`

	checkCounts := func(workspaces, repositories int) resource.TestCheckFunc {
		return func(*terraform.State) error {
			if n := mock.WorkspaceCount(); n != workspaces {
				return fmt.Errorf("expected %d workspace(s) in RepoFlow, got %d", workspaces, n)
			}
			if n := mock.RepositoryCount(); n != repositories {
				return fmt.Errorf("expected %d repository(ies) in RepoFlow, got %d", repositories, n)
			}
			return nil
		}
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		CheckDestroy:             checkMockEmpty(mock),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check:  checkCounts(1, 1),
			},
			// Repository deleted: only the repository is recreated
			{
				PreConfig: func() { mock.DeleteOutside("test-repo") },
				Config:    config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("repoflow_repository.test", plancheck.ResourceActionCreate),
						plancheck.ExpectResourceAction("repoflow_workspace.test", plancheck.ResourceActionNoop),
					},
				},
				Check: checkCounts(1, 1),
			},
			// Workspace deleted with its repositories: both are recreated
			{
				PreConfig: func() { mock.DeleteOutside("test") },
				Config:    config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("repoflow_workspace.test", plancheck.ResourceActionCreate),
						plancheck.ExpectResourceAction("repoflow_repository.test", plancheck.ResourceActionCreate),
					},
				},
				Check: checkCounts(1, 1),
			},
		},
	})
}
