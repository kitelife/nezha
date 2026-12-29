package mr

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProjectStoreLifecycle(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "db", "mr.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer store.Close()

	id, err := store.CreateProject(Project{Name: "Nezha", RepoPath: "/tmp/nezha"})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if _, err := store.CreateProject(Project{Name: "Other", RepoPath: "/tmp/other"}); err != nil {
		t.Fatalf("CreateProject second: %v", err)
	}

	projects, err := store.ListProjects()
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(projects) != 2 || projects[0].Name != "Nezha" || projects[0].RepoPath != "/tmp/nezha" {
		t.Fatalf("ListProjects = %+v", projects)
	}
	if projects[0].CreatedAt == "" || projects[0].UpdatedAt == "" {
		t.Errorf("timestamps missing: %+v", projects[0])
	}

	if err := store.UpdateProject(Project{ID: id, Name: "Nezha2", RepoPath: "/tmp/nezha2"}); err != nil {
		t.Fatalf("UpdateProject: %v", err)
	}
	got, err := store.GetProject(id)
	if err != nil {
		t.Fatalf("GetProject: %v", err)
	}
	if got.Name != "Nezha2" || got.RepoPath != "/tmp/nezha2" {
		t.Errorf("GetProject = %+v", got)
	}

	if err := store.UpdateProject(Project{ID: 999, Name: "missing", RepoPath: "/tmp/missing"}); err == nil {
		t.Error("UpdateProject updated a missing project")
	}
	if _, err := store.GetProject(999); err == nil {
		t.Error("GetProject found a missing project")
	}

	if err := store.DeleteProject(id); err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}
	projects, err = store.ListProjects()
	if err != nil {
		t.Fatalf("ListProjects after delete: %v", err)
	}
	if len(projects) != 1 || projects[0].Name != "Other" {
		t.Errorf("ListProjects after delete = %+v", projects)
	}
}

func TestNormalizeProject(t *testing.T) {
	dir := t.TempDir()
	project, err := NormalizeProject(Project{Name: "  Nezha  ", RepoPath: "  " + dir + "  "})
	if err != nil {
		t.Fatalf("NormalizeProject: %v", err)
	}
	if project.Name != "Nezha" || project.RepoPath != dir {
		t.Errorf("NormalizeProject = %+v", project)
	}

	if _, err := NormalizeProject(Project{Name: " ", RepoPath: dir}); err == nil {
		t.Error("accepted an empty name")
	}
	if _, err := NormalizeProject(Project{Name: "Nezha", RepoPath: ""}); err == nil {
		t.Error("accepted an empty path")
	}
	missing := filepath.Join(dir, "missing")
	if err := os.RemoveAll(missing); err != nil {
		t.Fatal(err)
	}
	if _, err := NormalizeProject(Project{Name: "Nezha", RepoPath: missing}); err == nil {
		t.Error("accepted a missing directory")
	}
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NormalizeProject(Project{Name: "Nezha", RepoPath: file}); err == nil {
		t.Error("accepted a file as the directory")
	}
}
