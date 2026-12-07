package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/fe80/go-repoflow/pkg/repoflow"
)

const mockAPIKey = "test-token"

// mockRepoflow is an in-memory fake of the RepoFlow API, shaped after the
// responses decoded by github.com/fe80/go-repoflow.
type mockRepoflow struct {
	t      *testing.T
	server *httptest.Server

	mu         sync.Mutex
	seq        int
	workspaces map[string]*repoflow.Workspace             // by id
	repos      map[string]map[string]*repoflow.Repository // workspace id -> repository id
	// visibility is write-only in the API: GET on a repository does not return it.
	visibility map[string]repoflow.RepositoryVisibilityOptions // by repository id
	patches    map[string]int                                  // PATCH calls by repository id
}

func newMockRepoflow(t *testing.T) *mockRepoflow {
	t.Helper()

	m := &mockRepoflow{
		t:          t,
		workspaces: map[string]*repoflow.Workspace{},
		repos:      map[string]map[string]*repoflow.Repository{},
		visibility: map[string]repoflow.RepositoryVisibilityOptions{},
		patches:    map[string]int{},
	}
	m.server = httptest.NewServer(http.HandlerFunc(m.handle))
	t.Cleanup(m.server.Close)

	return m
}

func (m *mockRepoflow) URL() string {
	return m.server.URL
}

// providerConfig returns a provider block pointing at the mock server.
func (m *mockRepoflow) providerConfig() string {
	return fmt.Sprintf(`
provider "repoflow" {
  base_url = %q
  api_key  = %q
}
`, m.URL(), mockAPIKey)
}

func (m *mockRepoflow) nextID(prefix string) string {
	m.seq++
	return fmt.Sprintf("%s-%d", prefix, m.seq)
}

// AddWorkspace seeds a workspace, as if created outside Terraform.
func (m *mockRepoflow) AddWorkspace(name string) *repoflow.Workspace {
	m.mu.Lock()
	defer m.mu.Unlock()

	ws := &repoflow.Workspace{Id: m.nextID("ws"), Name: name}
	m.workspaces[ws.Id] = ws
	m.repos[ws.Id] = map[string]*repoflow.Repository{}

	return ws
}

// AddRepository seeds a repository, as if created outside Terraform.
func (m *mockRepoflow) AddRepository(workspaceID string, rp repoflow.Repository) *repoflow.Repository {
	m.mu.Lock()
	defer m.mu.Unlock()

	rp.Id = m.nextID("repo")
	rp.WorkspaceId = workspaceID
	if rp.Status == "" {
		rp.Status = "active"
	}
	m.repos[workspaceID][rp.Id] = &rp

	return &rp
}

func (m *mockRepoflow) WorkspaceCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return len(m.workspaces)
}

// DeleteOutside deletes a workspace (with its repositories) or a repository
// by name, as if it was deleted outside Terraform.
func (m *mockRepoflow) DeleteOutside(name string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if ws := m.findWorkspace(name); ws != nil {
		delete(m.workspaces, ws.Id)
		delete(m.repos, ws.Id)
		return
	}
	for wsID := range m.repos {
		if rp := m.findRepository(wsID, name); rp != nil {
			delete(m.repos[wsID], rp.Id)
			return
		}
	}
	m.t.Fatalf("DeleteOutside: %q not found", name)
}

// Visibility returns the visibility last set on a repository.
func (m *mockRepoflow) Visibility(repositoryID string) (repoflow.RepositoryVisibilityOptions, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	v, ok := m.visibility[repositoryID]
	return v, ok
}

// PatchCount returns the number of PATCH calls received for a repository.
func (m *mockRepoflow) PatchCount(repositoryID string) int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.patches[repositoryID]
}

// RepositoryByName returns a copy of a repository, or nil when it does not exist.
func (m *mockRepoflow) RepositoryByName(name string) *repoflow.Repository {
	m.mu.Lock()
	defer m.mu.Unlock()

	for wsID := range m.repos {
		if rp := m.findRepository(wsID, name); rp != nil {
			c := *rp
			return &c
		}
	}
	return nil
}

func (m *mockRepoflow) RepositoryCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	n := 0
	for _, rps := range m.repos {
		n += len(rps)
	}

	return n
}

// findWorkspace resolves a workspace by id or by name, like the API does.
func (m *mockRepoflow) findWorkspace(key string) *repoflow.Workspace {
	if ws, ok := m.workspaces[key]; ok {
		return ws
	}
	for _, ws := range m.workspaces {
		if ws.Name == key {
			return ws
		}
	}

	return nil
}

// findRepository resolves a repository by id or by name inside a workspace.
func (m *mockRepoflow) findRepository(workspaceID, key string) *repoflow.Repository {
	if rp, ok := m.repos[workspaceID][key]; ok {
		return rp
	}
	for _, rp := range m.repos[workspaceID] {
		if rp.Name == key {
			return rp
		}
	}

	return nil
}

func (m *mockRepoflow) handle(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+mockAPIKey {
		writeErrors(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	path, ok := strings.CutPrefix(r.URL.Path, repoflow.WorkspacesEndpoint)
	if !ok {
		writeErrors(w, http.StatusNotFound, "not found")
		return
	}

	var parts []string
	if p := strings.Trim(path, "/"); p != "" {
		parts = strings.Split(p, "/")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	switch {
	case len(parts) == 0:
		m.handleWorkspaces(w, r)
	case len(parts) == 1:
		m.handleWorkspace(w, r, parts[0])
	case parts[1] != strings.Trim(repoflow.RepositoryEndpoint, "/"):
		writeErrors(w, http.StatusNotFound, "not found")
	case len(parts) == 2:
		m.handleRepositories(w, r, parts[0])
	case len(parts) == 3:
		m.handleRepository(w, r, parts[0], parts[2])
	case len(parts) == 4:
		m.handleRepositoryPatch(w, r, parts[0], parts[2], parts[3])
	default:
		writeErrors(w, http.StatusNotFound, "not found")
	}
}

func (m *mockRepoflow) handleWorkspaces(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		list := []repoflow.Workspaces{}
		for _, ws := range m.workspaces {
			list = append(list, repoflow.Workspaces{Id: ws.Id, Name: ws.Name})
		}
		writeJSON(w, http.StatusOK, list)

	case http.MethodPost:
		var opts repoflow.WorkspaceOptions
		if !m.decode(w, r, &opts) {
			return
		}
		if opts.Name == "" {
			writeErrors(w, http.StatusBadRequest, "name is required")
			return
		}
		if m.findWorkspace(opts.Name) != nil {
			writeErrors(w, http.StatusConflict, "workspace already exists")
			return
		}
		ws := &repoflow.Workspace{Id: m.nextID("ws"), Name: opts.Name}
		m.workspaces[ws.Id] = ws
		m.repos[ws.Id] = map[string]*repoflow.Repository{}
		writeJSON(w, http.StatusOK, ws)

	default:
		writeErrors(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (m *mockRepoflow) handleWorkspace(w http.ResponseWriter, r *http.Request, key string) {
	ws := m.findWorkspace(key)
	if ws == nil {
		writeErrors(w, http.StatusNotFound, "workspace not found")
		return
	}

	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, ws)

	case http.MethodDelete:
		delete(m.workspaces, ws.Id)
		delete(m.repos, ws.Id)
		writeJSON(w, http.StatusOK, ws)

	default:
		writeErrors(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (m *mockRepoflow) handleRepositories(w http.ResponseWriter, r *http.Request, wsKey string) {
	ws := m.findWorkspace(wsKey)
	if ws == nil {
		writeErrors(w, http.StatusNotFound, "workspace not found")
		return
	}
	if r.Method != http.MethodGet {
		writeErrors(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	list := []repoflow.Repositories{}
	for _, rp := range m.repos[ws.Id] {
		list = append(list, repoflow.Repositories{
			Id: rp.Id, Name: rp.Name, PackageType: rp.PackageType,
			RepositoryType: rp.RepositoryType, Status: rp.Status,
		})
	}
	writeJSON(w, http.StatusOK, list)
}

func (m *mockRepoflow) handleRepository(w http.ResponseWriter, r *http.Request, wsKey, key string) {
	ws := m.findWorkspace(wsKey)
	if ws == nil {
		writeErrors(w, http.StatusNotFound, "workspace not found")
		return
	}

	if r.Method == http.MethodPost {
		m.createRepository(w, r, ws, key)
		return
	}

	rp := m.findRepository(ws.Id, key)
	if rp == nil {
		writeErrors(w, http.StatusNotFound, "repository not found")
		return
	}

	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, rp)

	case http.MethodDelete:
		delete(m.repos[ws.Id], rp.Id)
		writeJSON(w, http.StatusOK, repoflow.RepostotryDelete{RepositoryId: rp.Id, Status: "deleted"})

	default:
		writeErrors(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (m *mockRepoflow) handleRepositoryPatch(w http.ResponseWriter, r *http.Request, wsKey, key, action string) {
	ws := m.findWorkspace(wsKey)
	if ws == nil {
		writeErrors(w, http.StatusNotFound, "workspace not found")
		return
	}
	rp := m.findRepository(ws.Id, key)
	if rp == nil {
		writeErrors(w, http.StatusNotFound, "repository not found")
		return
	}
	if r.Method != http.MethodPatch {
		writeErrors(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	switch action {
	case "remote":
		if rp.RepositoryType != "remote" {
			writeErrors(w, http.StatusBadRequest, "not a remote repository")
			return
		}
		var opts repoflow.RepositoryRemoteUpdateOptions
		if !m.decode(w, r, &opts) {
			return
		}
		if opts.RemoteRepositoryUrl != nil {
			rp.RemoteRepositoryUrl = opts.RemoteRepositoryUrl
		}
		if opts.RemoteRepositoryUsername != nil {
			rp.RemoteRepositoryUsername = opts.RemoteRepositoryUsername
		}
		if opts.IsRemoteCacheEnabled != nil {
			rp.IsRemoteCacheEnabled = *opts.IsRemoteCacheEnabled
		}
		if opts.FileCacheTimeTillRevalidation != nil {
			rp.FileCacheTimeTillRevalidation = opts.FileCacheTimeTillRevalidation
		}
		if opts.MetadataCacheTimeTillRevalidation != nil {
			rp.MetadataCacheTimeTillRevalidation = opts.MetadataCacheTimeTillRevalidation
		}

	case "virtual":
		if rp.RepositoryType != "virtual" {
			writeErrors(w, http.StatusBadRequest, "not a virtual repository")
			return
		}
		var opts repoflow.RepositoryVirtualUpdateOptions
		if !m.decode(w, r, &opts) {
			return
		}
		if opts.ChildRepositoryIds != nil {
			children := []repoflow.ChildRepository{}
			for _, id := range opts.ChildRepositoryIds {
				child, ok := m.repos[ws.Id][id]
				if !ok {
					writeErrors(w, http.StatusBadRequest, fmt.Sprintf("child repository %s not found", id))
					return
				}
				children = append(children, repoflow.ChildRepository{Id: child.Id, Name: child.Name})
			}
			rp.ChildRepositories = children
		}
		if opts.UploadLocalRepositoryId != nil {
			upload, ok := m.repos[ws.Id][*opts.UploadLocalRepositoryId]
			if !ok {
				writeErrors(w, http.StatusBadRequest, "upload local repository not found")
				return
			}
			rp.UploadTargetLocalRepository = repoflow.UploadTargetLocalRepository{Id: upload.Id, Name: upload.Name}
		}

	case "visibility":
		var opts repoflow.RepositoryVisibilityOptions
		if !m.decode(w, r, &opts) {
			return
		}
		if opts.Visibility != "public" && opts.Visibility != "private" {
			writeErrors(w, http.StatusBadRequest, "visibility must be public or private")
			return
		}
		// Like RepoFlow: repositories start private, and making a private
		// repository private again is refused.
		if current, ok := m.visibility[rp.Id]; opts.Visibility == "private" && (!ok || current.Visibility == "private") {
			writeErrors(w, http.StatusBadRequest, "Repository is already private")
			return
		}
		if opts.RepositoryPermissionLevel == "" {
			opts.RepositoryPermissionLevel = "canView"
		}
		m.visibility[rp.Id] = opts
		m.patches[rp.Id]++
		writeJSON(w, http.StatusOK, repoflow.RepositoryVisibility{
			RepositoryId: rp.Id, WorkspaceId: ws.Id,
			Visibility: opts.Visibility, RepositoryPermissionLevel: opts.RepositoryPermissionLevel,
		})
		return

	default:
		writeErrors(w, http.StatusNotFound, "not found")
		return
	}

	m.patches[rp.Id]++
	writeJSON(w, http.StatusOK, rp)
}

func (m *mockRepoflow) createRepository(w http.ResponseWriter, r *http.Request, ws *repoflow.Workspace, repositoryType string) {
	rp := &repoflow.Repository{
		WorkspaceId:    ws.Id,
		RepositoryType: repositoryType,
		Status:         "active",
	}

	switch repositoryType {
	case "local":
		var opts repoflow.RepositoryOptions
		if !m.decode(w, r, &opts) {
			return
		}
		rp.Name, rp.PackageType = opts.Name, opts.PackageType

	case "remote":
		var opts repoflow.RepositoryRemoteOptions
		if !m.decode(w, r, &opts) {
			return
		}
		if opts.RemoteRepositoryUrl == "" {
			writeErrors(w, http.StatusBadRequest, "remoteRepositoryUrl is required")
			return
		}
		rp.Name, rp.PackageType = opts.Name, opts.PackageType
		rp.RemoteRepositoryUrl = &opts.RemoteRepositoryUrl
		if opts.RemoteRepositoryUsername != "" {
			rp.RemoteRepositoryUsername = &opts.RemoteRepositoryUsername
		}
		// The password is write-only: it is never returned by the API.
		rp.IsRemoteCacheEnabled = opts.IsRemoteCacheEnabled
		rp.FileCacheTimeTillRevalidation = opts.FileCacheTimeTillRevalidation
		rp.MetadataCacheTimeTillRevalidation = opts.MetadataCacheTimeTillRevalidation

	case "virtual":
		var opts repoflow.RepositoryVirtualOptions
		if !m.decode(w, r, &opts) {
			return
		}
		rp.Name, rp.PackageType = opts.Name, opts.PackageType
		rp.ChildRepositories = []repoflow.ChildRepository{}
		for _, id := range opts.ChildRepositoryIds {
			child, ok := m.repos[ws.Id][id]
			if !ok {
				writeErrors(w, http.StatusBadRequest, fmt.Sprintf("child repository %s not found", id))
				return
			}
			rp.ChildRepositories = append(rp.ChildRepositories, repoflow.ChildRepository{Id: child.Id, Name: child.Name})
		}
		if opts.UploadLocalRepositoryId != "" {
			upload, ok := m.repos[ws.Id][opts.UploadLocalRepositoryId]
			if !ok {
				writeErrors(w, http.StatusBadRequest, "upload local repository not found")
				return
			}
			// The API answers with the target object, not with uploadLocalRepositoryId.
			rp.UploadTargetLocalRepository = repoflow.UploadTargetLocalRepository{Id: upload.Id, Name: upload.Name}
		}

	default:
		writeErrors(w, http.StatusNotFound, "not found")
		return
	}

	if rp.Name == "" || rp.PackageType == "" {
		writeErrors(w, http.StatusBadRequest, "name and packageType are required")
		return
	}
	if m.findRepository(ws.Id, rp.Name) != nil {
		writeErrors(w, http.StatusConflict, "repository already exists")
		return
	}

	rp.Id = m.nextID("repo")
	m.repos[ws.Id][rp.Id] = rp
	writeJSON(w, http.StatusOK, rp)
}

func (m *mockRepoflow) decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErrors(w, http.StatusBadRequest, fmt.Sprintf("invalid body: %s", err))
		return false
	}

	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErrors(w http.ResponseWriter, status int, errs ...string) {
	writeJSON(w, status, repoflow.APIErrors{Errors: errs})
}
