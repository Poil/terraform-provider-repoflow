package provider

import (
	"regexp"
	"testing"

	"github.com/fe80/go-repoflow/pkg/repoflow"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestRepositoryDataSource(t *testing.T) {
	mock := newMockRepoflow(t)
	ws := mock.AddWorkspace("test")
	url := "https://registry.npmjs.org"
	cache := 500
	local := mock.AddRepository(ws.Id, repoflow.Repository{Name: "local", RepositoryType: "local", PackageType: "npm"})
	remote := mock.AddRepository(ws.Id, repoflow.Repository{
		Name: "remote", RepositoryType: "remote", PackageType: "npm",
		RemoteRepositoryUrl: &url, IsRemoteCacheEnabled: true, FileCacheTimeTillRevalidation: &cache,
	})
	virtual := mock.AddRepository(ws.Id, repoflow.Repository{
		Name: "virtual", RepositoryType: "virtual", PackageType: "npm",
		ChildRepositories: []repoflow.ChildRepository{{Id: local.Id, Name: local.Name}, {Id: remote.Id, Name: remote.Name}},
	})

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				// The workspace is looked up by name, the state keeps its id.
				Config: mock.providerConfig() + `
data "repoflow_repository" "local" {
  name      = "local"
  workspace = "test"
}

data "repoflow_repository" "remote" {
  name      = "remote"
  workspace = "test"
}

data "repoflow_repository" "virtual" {
  name      = "virtual"
  workspace = "test"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.repoflow_repository.local", "id", ws.Id+"/"+local.Id),
					resource.TestCheckResourceAttr("data.repoflow_repository.local", "repository_id", local.Id),
					resource.TestCheckResourceAttr("data.repoflow_repository.local", "workspace", ws.Id),
					resource.TestCheckResourceAttr("data.repoflow_repository.local", "repository_type", "local"),
					resource.TestCheckResourceAttr("data.repoflow_repository.local", "package_type", "npm"),
					resource.TestCheckResourceAttr("data.repoflow_repository.local", "status", "active"),
					resource.TestCheckNoResourceAttr("data.repoflow_repository.local", "child_repository_ids"),

					resource.TestCheckResourceAttr("data.repoflow_repository.remote", "remote_repository_url", url),
					resource.TestCheckResourceAttr("data.repoflow_repository.remote", "remote_cache_enabled", "true"),
					resource.TestCheckResourceAttr("data.repoflow_repository.remote", "file_cache_time_till_revalidation", "500"),

					resource.TestCheckResourceAttr("data.repoflow_repository.virtual", "id", ws.Id+"/"+virtual.Id),
					resource.TestCheckResourceAttr("data.repoflow_repository.virtual", "child_repository_ids.#", "2"),
					resource.TestCheckResourceAttr("data.repoflow_repository.virtual", "child_repository_ids.0", local.Id),
					resource.TestCheckResourceAttr("data.repoflow_repository.virtual", "child_repository_ids.1", remote.Id),
				),
			},
		},
	})
}

func TestRepositoryDataSource_NotFound(t *testing.T) {
	mock := newMockRepoflow(t)
	mock.AddWorkspace("test")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: mock.providerConfig() + `
data "repoflow_repository" "test" {
  name      = "missing"
  workspace = "test"
}
`,
				ExpectError: regexp.MustCompile(`repository not found`),
			},
		},
	})
}
