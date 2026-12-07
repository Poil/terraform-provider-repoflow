package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestRepositoryResource(t *testing.T) {
	mock := newMockRepoflow(t)

	config := mock.providerConfig() + `
resource "repoflow_workspace" "test" {
  name = "test"
}

resource "repoflow_repository" "local" {
  name            = "local"
  workspace       = repoflow_workspace.test.id
  repository_type = "local"
  package_type    = "npm"
}

resource "repoflow_repository" "remote" {
  name                              = "remote"
  workspace                         = repoflow_workspace.test.id
  repository_type                   = "remote"
  package_type                      = "npm"
  remote_repository_url             = "https://registry.npmjs.org"
  remote_repository_username        = "user"
  remote_cache_enabled              = true
  file_cache_time_till_revalidation = 500
}

resource "repoflow_repository" "virtual" {
  name                 = "virtual"
  workspace            = repoflow_workspace.test.id
  repository_type      = "virtual"
  package_type         = "npm"
  child_repository_ids = [
    repoflow_repository.local.repository_id,
    repoflow_repository.remote.repository_id,
  ]
}
`

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		CheckDestroy:             checkMockEmpty(mock),
		Steps: []resource.TestStep{
			// Create and Read
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					// local
					resource.TestCheckResourceAttrPair("repoflow_repository.local", "workspace", "repoflow_workspace.test", "id"),
					resource.TestCheckResourceAttr("repoflow_repository.local", "name", "local"),
					resource.TestCheckResourceAttr("repoflow_repository.local", "repository_type", "local"),
					resource.TestCheckResourceAttr("repoflow_repository.local", "package_type", "npm"),
					resource.TestCheckResourceAttr("repoflow_repository.local", "remote_cache_enabled", "false"),
					resource.TestMatchResourceAttr("repoflow_repository.local", "repository_id", regexp.MustCompile(`^repo-\d+$`)),
					checkRepositoryStateID("repoflow_repository.local"),
					// remote
					resource.TestCheckResourceAttr("repoflow_repository.remote", "repository_type", "remote"),
					resource.TestCheckResourceAttr("repoflow_repository.remote", "remote_repository_url", "https://registry.npmjs.org"),
					resource.TestCheckResourceAttr("repoflow_repository.remote", "remote_repository_username", "user"),
					resource.TestCheckResourceAttr("repoflow_repository.remote", "remote_cache_enabled", "true"),
					resource.TestCheckResourceAttr("repoflow_repository.remote", "file_cache_time_till_revalidation", "500"),
					resource.TestCheckNoResourceAttr("repoflow_repository.remote", "metadata_cache_time_till_revalidation"),
					checkRepositoryStateID("repoflow_repository.remote"),
					// virtual
					resource.TestCheckResourceAttr("repoflow_repository.virtual", "repository_type", "virtual"),
					resource.TestCheckResourceAttr("repoflow_repository.virtual", "child_repository_ids.#", "2"),
					resource.TestCheckResourceAttrPair("repoflow_repository.virtual", "child_repository_ids.0", "repoflow_repository.local", "repository_id"),
					resource.TestCheckResourceAttrPair("repoflow_repository.virtual", "child_repository_ids.1", "repoflow_repository.remote", "repository_id"),
					checkRepositoryStateID("repoflow_repository.virtual"),
				),
			},
			// Import, with the workspaceId/repositoryId format
			{
				ResourceName:      "repoflow_repository.local",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "repoflow_repository.virtual",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestRepositoryResource_ImportInvalidID(t *testing.T) {
	mock := newMockRepoflow(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:        mock.providerConfig() + `resource "repoflow_repository" "test" {}`,
				ResourceName:  "repoflow_repository.test",
				ImportState:   true,
				ImportStateId: "no-slash",
				ExpectError:   regexp.MustCompile(`Id use format: workspaceId/repositoryId`),
			},
		},
	})
}

func TestRepositoryResource_Validation(t *testing.T) {
	mock := newMockRepoflow(t)
	ws := mock.AddWorkspace("test")

	tests := map[string]struct {
		attributes  string
		expectError *regexp.Regexp
	}{
		"invalid repository type": {
			attributes:  "repository_type = \"proxy\"\n  package_type = \"npm\"",
			expectError: regexp.MustCompile(`Attribute repository_type value must be one of`),
		},
		"invalid package type": {
			attributes:  "repository_type = \"local\"\n  package_type = \"apk\"",
			expectError: regexp.MustCompile(`Attribute package_type value must be one of`),
		},
		"remote without url": {
			attributes:  "repository_type = \"remote\"\n  package_type = \"npm\"",
			expectError: regexp.MustCompile(`'remote_repository_url' is mandatory for remote repository type`),
		},
		"invalid visibility": {
			attributes:  "repository_type = \"local\"\n  package_type = \"npm\"\n  visibility = \"internal\"",
			expectError: regexp.MustCompile(`Attribute visibility value must be one of`),
		},
		"invalid anonymous permission level": {
			attributes:  "repository_type = \"local\"\n  package_type = \"npm\"\n  anonymous_permission_level = \"canDelete\"",
			expectError: regexp.MustCompile(`Attribute anonymous_permission_level value must be one of`),
		},
		"virtual without children": {
			attributes:  "repository_type = \"virtual\"\n  package_type = \"npm\"",
			expectError: regexp.MustCompile("`child_repository_ids` is required for virtual repository type"),
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testProtoV6ProviderFactories,
				Steps: []resource.TestStep{
					{
						Config: mock.providerConfig() + fmt.Sprintf(`
resource "repoflow_repository" "test" {
  name      = "test"
  workspace = %q
  %s
}
`, ws.Id, tt.attributes),
						ExpectError: tt.expectError,
					},
				},
			})
		})
	}

	if n := mock.RepositoryCount(); n != 0 {
		t.Errorf("invalid configurations created %d repository(ies)", n)
	}
}

// checkRepositoryStateID checks that the state id is workspaceId/repositoryId.
func checkRepositoryStateID(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("%s not found in state", name)
		}
		attrs := rs.Primary.Attributes
		if want := attrs["workspace"] + "/" + attrs["repository_id"]; attrs["id"] != want {
			return fmt.Errorf("%s: id = %q, want %q", name, attrs["id"], want)
		}
		return nil
	}
}

func TestRepositoryResource_UpdateInPlace(t *testing.T) {
	mock := newMockRepoflow(t)
	ws := mock.AddWorkspace("test")

	config := func(url string, cache bool, fileCache int, password string, children, upload string) string {
		return mock.providerConfig() + fmt.Sprintf(`
resource "repoflow_repository" "local1" {
  name            = "local1"
  workspace       = %[1]q
  repository_type = "local"
  package_type    = "npm"
}

resource "repoflow_repository" "local2" {
  name            = "local2"
  workspace       = %[1]q
  repository_type = "local"
  package_type    = "npm"
}

resource "repoflow_repository" "remote" {
  name                              = "remote"
  workspace                         = %[1]q
  repository_type                   = "remote"
  package_type                      = "npm"
  remote_repository_url             = %[2]q
  remote_repository_password        = %[5]q
  remote_cache_enabled              = %[3]t
  file_cache_time_till_revalidation = %[4]d
}

resource "repoflow_repository" "virtual" {
  name                       = "virtual"
  workspace                  = %[1]q
  repository_type            = "virtual"
  package_type               = "npm"
  child_repository_ids       = [%[6]s]
  upload_local_repository_id = %[7]s
}
`, ws.Id, url, cache, fileCache, password, children, upload)
	}

	inPlace := resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction("repoflow_repository.remote", plancheck.ResourceActionUpdate),
			plancheck.ExpectResourceAction("repoflow_repository.virtual", plancheck.ResourceActionUpdate),
		},
	}
	var remoteID, virtualID string

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		CheckDestroy:             checkMockRepositoriesEmpty(mock),
		Steps: []resource.TestStep{
			{
				Config: config("https://a.example", false, 500, "p1",
					"repoflow_repository.local1.repository_id", "repoflow_repository.local1.repository_id"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("repoflow_repository.virtual", "upload_local_repository_id", "repoflow_repository.local1", "repository_id"),
					resource.TestCheckResourceAttr("repoflow_repository.remote", "remote_repository_password", "p1"),
					func(s *terraform.State) error {
						remoteID = s.RootModule().Resources["repoflow_repository.remote"].Primary.Attributes["repository_id"]
						virtualID = s.RootModule().Resources["repoflow_repository.virtual"].Primary.Attributes["repository_id"]
						return nil
					},
				),
			},
			{
				Config: config("https://b.example", true, 1000, "p2",
					"repoflow_repository.local1.repository_id, repoflow_repository.local2.repository_id",
					"repoflow_repository.local2.repository_id"),
				ConfigPlanChecks: inPlace,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPtr("repoflow_repository.remote", "repository_id", &remoteID),
					resource.TestCheckResourceAttrPtr("repoflow_repository.virtual", "repository_id", &virtualID),
					resource.TestCheckResourceAttr("repoflow_repository.remote", "remote_repository_url", "https://b.example"),
					resource.TestCheckResourceAttr("repoflow_repository.remote", "remote_cache_enabled", "true"),
					resource.TestCheckResourceAttr("repoflow_repository.remote", "file_cache_time_till_revalidation", "1000"),
					resource.TestCheckResourceAttr("repoflow_repository.remote", "remote_repository_password", "p2"),
					resource.TestCheckResourceAttr("repoflow_repository.virtual", "child_repository_ids.#", "2"),
					resource.TestCheckResourceAttrPair("repoflow_repository.virtual", "upload_local_repository_id", "repoflow_repository.local2", "repository_id"),
					func(*terraform.State) error {
						rp := mock.RepositoryByName("remote")
						if rp == nil || rp.RemoteRepositoryUrl == nil || *rp.RemoteRepositoryUrl != "https://b.example" || !rp.IsRemoteCacheEnabled {
							return fmt.Errorf("remote repository not updated in RepoFlow: %+v", rp)
						}
						if n := mock.PatchCount(remoteID); n != 1 {
							return fmt.Errorf("expected 1 PATCH on the remote repository, got %d", n)
						}
						if n := mock.PatchCount(virtualID); n != 1 {
							return fmt.Errorf("expected 1 PATCH on the virtual repository, got %d", n)
						}
						return nil
					},
				),
			},
		},
	})
}

func TestRepositoryResource_Visibility(t *testing.T) {
	mock := newMockRepoflow(t)
	ws := mock.AddWorkspace("test")

	config := func(visibility string) string {
		return mock.providerConfig() + fmt.Sprintf(`
resource "repoflow_repository" "test" {
  name            = "test"
  workspace       = %q
  repository_type = "local"
  package_type    = "npm"
  %s
}
`, ws.Id, visibility)
	}

	checkVisibility := func(visibility, level string) resource.TestCheckFunc {
		return func(s *terraform.State) error {
			id := s.RootModule().Resources["repoflow_repository.test"].Primary.Attributes["repository_id"]
			got, ok := mock.Visibility(id)
			if !ok || got.Visibility != visibility || got.RepositoryPermissionLevel != level {
				return fmt.Errorf("visibility in RepoFlow = %+v, want %s/%s", got, visibility, level)
			}
			return nil
		}
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		CheckDestroy:             checkMockRepositoriesEmpty(mock),
		Steps: []resource.TestStep{
			{
				Config: config(`visibility = "public"
  anonymous_permission_level = "canDeploy"`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("repoflow_repository.test", "visibility", "public"),
					resource.TestCheckResourceAttr("repoflow_repository.test", "anonymous_permission_level", "canDeploy"),
					checkVisibility("public", "canDeploy"),
				),
			},
			{
				Config: config(`visibility = "private"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("repoflow_repository.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("repoflow_repository.test", "visibility", "private"),
					checkVisibility("private", "canView"),
				),
			},
		},
	})
}

// RepoFlow answers 400 "Repository is already private" when a private
// repository is made private again, e.g. a new repository or an imported one.
func TestRepositoryResource_VisibilityAlreadyPrivate(t *testing.T) {
	mock := newMockRepoflow(t)
	ws := mock.AddWorkspace("test")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		CheckDestroy:             checkMockRepositoriesEmpty(mock),
		Steps: []resource.TestStep{
			{
				Config: mock.providerConfig() + fmt.Sprintf(`
resource "repoflow_repository" "test" {
  name            = "test"
  workspace       = %q
  repository_type = "local"
  package_type    = "npm"
  visibility      = "private"
}
`, ws.Id),
				Check: resource.TestCheckResourceAttr("repoflow_repository.test", "visibility", "private"),
			},
		},
	})
}

func TestRepositoryResource_WorkspaceName(t *testing.T) {
	mock := newMockRepoflow(t)
	ws := mock.AddWorkspace("test")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		CheckDestroy:             checkMockRepositoriesEmpty(mock),
		Steps: []resource.TestStep{
			{
				Config: mock.providerConfig() + `
resource "repoflow_repository" "test" {
  name            = "test"
  workspace       = "test"
  repository_type = "local"
  package_type    = "npm"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("repoflow_repository.test", "workspace", "test"),
					resource.TestMatchResourceAttr("repoflow_repository.test", "id", regexp.MustCompile("^"+ws.Id+`/repo-\d+$`)),
				),
			},
			// The state id must not change on refresh.
			{
				RefreshState: true,
				Check:        resource.TestMatchResourceAttr("repoflow_repository.test", "id", regexp.MustCompile("^"+ws.Id+`/repo-\d+$`)),
			},
		},
	})
}

// checkMockRepositoriesEmpty checks that every repository was deleted.
func checkMockRepositoriesEmpty(mock *mockRepoflow) resource.TestCheckFunc {
	return func(*terraform.State) error {
		if n := mock.RepositoryCount(); n != 0 {
			return fmt.Errorf("%d repository(ies) left in RepoFlow after destroy", n)
		}
		return nil
	}
}
