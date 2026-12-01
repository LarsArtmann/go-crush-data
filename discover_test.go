package crushdata

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// writeRegistry writes a projects.json registry into globalDir.
func writeRegistry(t *testing.T, globalDir string, content string) {
	t.Helper()

	if err := os.MkdirAll(globalDir, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(globalDir, RegistryName), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// makeProjectDB creates a non-empty crush.db inside dataDir.
func makeProjectDB(t *testing.T, dataDir string) {
	t.Helper()

	createDBAt(t, filepath.Join(dataDir, DBName), schemaCurrent, nil)
}

func TestDiscoverProjectsRegistryFirst(t *testing.T) {
	t.Parallel()

	globalDir := t.TempDir()
	dataDir := t.TempDir()
	makeProjectDB(t, dataDir)

	writeRegistry(t, globalDir, `{"projects":[
		{"path":"/repo/proj","data_dir":`+jsonString(dataDir)+`,"last_accessed":"2026-08-15T10:00:00Z"}
	]}`)

	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{GlobalDataDir: globalDir})
	if err != nil {
		t.Fatalf("DiscoverProjects: %v", err)
	}

	if len(projects) != 1 {
		t.Fatalf("projects = %d, want 1", len(projects))
	}

	if projects[0].Path != "/repo/proj" || projects[0].DataDir != dataDir {
		t.Fatalf("project = %+v", projects[0])
	}

	want := time.Date(2026, 8, 15, 10, 0, 0, 0, time.UTC)
	if !projects[0].LastAccessed.Equal(want) {
		t.Fatalf("LastAccessed = %v, want %v", projects[0].LastAccessed, want)
	}
}

// jsonString quotes s as a JSON string with escaped backslashes, so temp-dir
// paths embed correctly in registry/CLI fixtures on every platform (Windows
// paths contain raw backslashes). Pinned by TestJSONString.
func jsonString(s string) string {
	return `"` + strings.ReplaceAll(s, `\`, `\\`) + `"`
}

// TestDiscoverProjectsDedupeSharedDataDir covers the registry quirk: many
// paths routing to one shared data_dir collapse to a single project, keeping
// the most recently accessed path.
func TestDiscoverProjectsDedupeSharedDataDir(t *testing.T) {
	t.Parallel()

	globalDir := t.TempDir()
	sharedDir := t.TempDir()
	otherDir := t.TempDir()
	makeProjectDB(t, sharedDir)
	makeProjectDB(t, otherDir)

	writeRegistry(t, globalDir, `{"projects":[
		{"path":"/home/lars/projects/sub-a","data_dir":`+jsonString(sharedDir)+`,"last_accessed":"2026-08-14T10:00:00Z"},
		{"path":"/home/lars/projects/sub-b","data_dir":`+jsonString(sharedDir)+`,"last_accessed":"2026-08-15T09:00:00Z"},
		{"path":"/home/lars/projects/sub-c","data_dir":`+jsonString(sharedDir)+`,"last_accessed":"2026-08-13T09:00:00Z"},
		{"path":"/repo/other","data_dir":`+jsonString(otherDir)+`,"last_accessed":"2026-08-15T11:00:00Z"}
	]}`)

	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{GlobalDataDir: globalDir})
	if err != nil {
		t.Fatalf("DiscoverProjects: %v", err)
	}

	if len(projects) != 2 {
		t.Fatalf("projects = %d, want 2 (shared dir deduped): %+v", len(projects), projects)
	}

	for _, project := range projects {
		if project.DataDir != sharedDir {
			continue
		}

		if project.Path != "/home/lars/projects/sub-b" {
			t.Fatalf("shared dir kept path %q, want newest-accessed sub-b", project.Path)
		}
	}
}

// TestDiscoverProjectsDedupeEqualLastAccessedKeepsFirst pins the tie-break:
// when two registry paths share a data_dir AND a last_accessed timestamp,
// the first registry entry wins (no reorder based on path).
func TestDiscoverProjectsDedupeEqualLastAccessedKeepsFirst(t *testing.T) {
	t.Parallel()

	globalDir := t.TempDir()
	sharedDir := t.TempDir()
	makeProjectDB(t, sharedDir)

	writeRegistry(t, globalDir, `{"projects":[
		{"path":"/home/lars/projects/first","data_dir":`+jsonString(sharedDir)+`,"last_accessed":"2026-08-15T10:00:00Z"},
		{"path":"/home/lars/projects/second","data_dir":`+jsonString(sharedDir)+`,"last_accessed":"2026-08-15T10:00:00Z"}
	]}`)

	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{GlobalDataDir: globalDir})
	if err != nil {
		t.Fatalf("DiscoverProjects: %v", err)
	}

	if len(projects) != 1 {
		t.Fatalf("projects = %d, want 1", len(projects))
	}

	if projects[0].Path != "/home/lars/projects/first" {
		t.Fatalf("Path = %q, want the first registry entry on ties", projects[0].Path)
	}
}

func TestDiscoverProjectsSkipsMissingDatabases(t *testing.T) {
	t.Parallel()

	globalDir := t.TempDir()

	writeRegistry(t, globalDir, `{"projects":[
		{"path":"/repo/fresh","data_dir":"/nonexistent/data-dir","last_accessed":"2026-08-15T10:00:00Z"}
	]}`)

	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{GlobalDataDir: globalDir})
	if err != nil {
		t.Fatalf("DiscoverProjects: %v", err)
	}

	if len(projects) != 0 {
		t.Fatalf("projects = %+v, want none (no crush.db yet)", projects)
	}
}

func TestDiscoverProjectsEmptyAndNullDataDir(t *testing.T) {
	t.Parallel()

	globalDir := t.TempDir()

	writeRegistry(t, globalDir, `{"projects":[
		{"path":"/repo/no-dir","data_dir":"","last_accessed":"2026-08-15T10:00:00Z"}
	]}`)

	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{GlobalDataDir: globalDir})
	if err != nil {
		t.Fatalf("DiscoverProjects: %v", err)
	}

	if len(projects) != 0 {
		t.Fatalf("projects = %+v, want none", projects)
	}
}

func TestDiscoverProjectsRegistryMissing(t *testing.T) {
	t.Parallel()

	_, err := DiscoverProjects(context.Background(), DiscoverOptions{GlobalDataDir: t.TempDir()})
	if !errors.Is(err, ErrRegistryNotFound) {
		t.Fatalf("err = %v, want ErrRegistryNotFound", err)
	}
}

func TestDiscoverProjectsRegistryMalformed(t *testing.T) {
	t.Parallel()

	globalDir := t.TempDir()
	writeRegistry(t, globalDir, `{not json`)

	_, err := DiscoverProjects(context.Background(), DiscoverOptions{GlobalDataDir: globalDir})
	if err == nil || errors.Is(err, ErrRegistryNotFound) {
		t.Fatalf("err = %v, want a parse error distinct from registry-missing", err)
	}
}

// A 0-byte registry is an empty registry, not a parse error: crush can leave
// an empty projects.json behind, and failing on it errors Discover AND
// poisons the CLI fallback (crush exits 1 parsing the same file). Mirrors
// ParseProjectsOutput's empty-input semantics.
func TestDiscoverProjectsRegistryEmpty(t *testing.T) {
	t.Parallel()

	globalDir := t.TempDir()
	writeRegistry(t, globalDir, "")

	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{GlobalDataDir: globalDir})
	if err != nil {
		t.Fatalf("DiscoverProjects: %v", err)
	}

	if len(projects) != 0 {
		t.Fatalf("projects = %d, want 0", len(projects))
	}
}
