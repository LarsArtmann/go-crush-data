package crushdata

import (
	"context"
	"testing"
	"time"
)

// TestDiscoverProjectsDedupeZeroTimestampLoses pins the documented claim:
// when two registry entries share a DataDir and one has a zero timestamp
// (missing or unparseable last_accessed), the non-zero entry wins.
func TestDiscoverProjectsDedupeZeroTimestampLoses(t *testing.T) {
	t.Parallel()

	globalDir := t.TempDir()
	sharedDir := t.TempDir()
	makeProjectDB(t, sharedDir)

	writeRegistry(t, globalDir, `{"projects":[
		{"path":"/repo/zero-ts","data_dir":`+jsonString(sharedDir)+`,"last_accessed":""},
		{"path":"/repo/real-ts","data_dir":`+jsonString(sharedDir)+`,"last_accessed":"2026-08-15T10:00:00Z"}
	]}`)

	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{GlobalDataDir: globalDir})
	if err != nil {
		t.Fatalf("DiscoverProjects: %v", err)
	}

	if len(projects) != 1 {
		t.Fatalf("projects = %d, want 1 (deduped)", len(projects))
	}

	if projects[0].Path != "/repo/real-ts" {
		t.Fatalf("Path = %q, want /repo/real-ts (non-zero timestamp wins)", projects[0].Path)
	}
}

// TestDiscoverProjectsDedupeZeroTimestampOnlyEntryStillAppears pins that a
// zero-timestamp entry is not silently dropped when it is the only entry for
// its DataDir.
func TestDiscoverProjectsDedupeZeroTimestampOnlyEntryStillAppears(t *testing.T) {
	t.Parallel()

	globalDir := t.TempDir()
	dataDir := t.TempDir()
	makeProjectDB(t, dataDir)

	writeRegistry(t, globalDir, `{"projects":[
		{"path":"/repo/zero-only","data_dir":`+jsonString(dataDir)+`,"last_accessed":""}
	]}`)

	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{GlobalDataDir: globalDir})
	if err != nil {
		t.Fatalf("DiscoverProjects: %v", err)
	}

	if len(projects) != 1 {
		t.Fatalf("projects = %d, want 1", len(projects))
	}

	if projects[0].Path != "/repo/zero-only" {
		t.Fatalf("Path = %q, want /repo/zero-only", projects[0].Path)
	}
}

// TestDiscoverProjectsOrderedByDataDir pins the documented ordering: results
// are sorted by DataDir ascending across multiple projects.
func TestDiscoverProjectsOrderedByDataDir(t *testing.T) {
	t.Parallel()

	globalDir := t.TempDir()
	dirA := t.TempDir()
	dirB := t.TempDir()
	dirC := t.TempDir()
	makeProjectDB(t, dirA)
	makeProjectDB(t, dirB)
	makeProjectDB(t, dirC)

	// Register in non-alphabetical order.
	writeRegistry(t, globalDir, `{"projects":[
		{"path":"/repo/charlie","data_dir":`+jsonString(dirC)+`,"last_accessed":"2026-08-15T10:00:00Z"},
		{"path":"/repo/alpha","data_dir":`+jsonString(dirA)+`,"last_accessed":"2026-08-15T10:00:00Z"},
		{"path":"/repo/bravo","data_dir":`+jsonString(dirB)+`,"last_accessed":"2026-08-15T10:00:00Z"}
	]}`)

	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{GlobalDataDir: globalDir})
	if err != nil {
		t.Fatalf("DiscoverProjects: %v", err)
	}

	if len(projects) != 3 {
		t.Fatalf("projects = %d, want 3", len(projects))
	}

	if projects[0].DataDir != dirA || projects[1].DataDir != dirB || projects[2].DataDir != dirC {
		got := []string{projects[0].DataDir, projects[1].DataDir, projects[2].DataDir}
		t.Fatalf("DataDirs not sorted ascending: %v", got)
	}
}

// TestDiscoverProjectsGlobalDataDirEnvIsADirectory pins the CRUSH_GLOBAL_DATA
// contract by running the real GlobalDataDir resolution (no test override):
// upstream joins file names into the env value's path — internal/config/
// load.go does filepath.Join(crushData, "crush.json") — meaning the variable
// names a DIRECTORY, never a file. Discovery must look for projects.json
// inside that directory exactly like upstream does.
func TestDiscoverProjectsGlobalDataDirEnvIsADirectory(t *testing.T) {
	globalDir := t.TempDir()
	dataDir := t.TempDir()
	makeProjectDB(t, dataDir)

	writeRegistry(t, globalDir, `{"projects":[
		{"path":"/repo/envdir","data_dir":`+jsonString(dataDir)+`,"last_accessed":"2026-08-15T10:00:00Z"}
	]}`)

	t.Setenv("CRUSH_GLOBAL_DATA", globalDir)

	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{})
	if err != nil {
		t.Fatalf("DiscoverProjects: %v", err)
	}

	if len(projects) != 1 || projects[0].Path != "/repo/envdir" || projects[0].DataDir != dataDir {
		t.Fatalf("projects = %+v, want the registry entry inside CRUSH_GLOBAL_DATA", projects)
	}
}

// TestRegistryLastAccessedUTCRoundTrip pins the registry timestamp contract:
// upstream Register() stamps every entry with time.Now().UTC() and writes
// RFC3339Nano (internal/projects/projects.go, verified v0.92.0), so real
// registries carry UTC timestamps, often with nanosecond precision.
// Discovery must round-trip such values exactly and normalize offset
// timestamps to UTC without shifting the instant.
func TestRegistryLastAccessedUTCRoundTrip(t *testing.T) {
	t.Parallel()

	globalDir := t.TempDir()
	nanoDir := t.TempDir()
	offsetDir := t.TempDir()
	makeProjectDB(t, nanoDir)
	makeProjectDB(t, offsetDir)

	writeRegistry(t, globalDir, `{"projects":[
		{"path":"/repo/nano","data_dir":`+jsonString(nanoDir)+`,"last_accessed":"2026-08-15T10:00:00.491439042Z"},
		{"path":"/repo/offset","data_dir":`+jsonString(offsetDir)+`,"last_accessed":"2026-08-15T12:00:00+02:00"}
	]}`)

	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{GlobalDataDir: globalDir})
	if err != nil {
		t.Fatalf("DiscoverProjects: %v", err)
	}

	byPath := make(map[string]time.Time, len(projects))
	for _, project := range projects {
		byPath[project.Path] = project.LastAccessed
	}

	wantNano := time.Date(2026, 8, 15, 10, 0, 0, 491439042, time.UTC)
	if got := byPath["/repo/nano"]; !got.Equal(wantNano) {
		t.Fatalf("nanosecond UTC timestamp = %v, want %v", got, wantNano)
	}

	wantOffset := time.Date(2026, 8, 15, 10, 0, 0, 0, time.UTC)
	if got := byPath["/repo/offset"]; !got.Equal(wantOffset) {
		t.Fatalf("offset timestamp = %v, want the same instant normalized to UTC (%v)", got, wantOffset)
	}
}

// TestDiscoverProjectsToleratesUnknownRegistryKeys pins forward
// compatibility: upstream owns projects.json and may grow top-level or
// entry-level fields in any release; a registry from a newer Crush must not
// break Discovery on this version.
func TestDiscoverProjectsToleratesUnknownRegistryKeys(t *testing.T) {
	t.Parallel()

	globalDir := t.TempDir()
	dataDir := t.TempDir()
	makeProjectDB(t, dataDir)

	writeRegistry(t, globalDir, `{"version":3,"cached_at":"2026-08-15T10:00:00Z","projects":[
		{"path":"/repo/future","data_dir":`+jsonString(dataDir)+`,"last_accessed":"2026-08-15T10:00:00Z","pinned":true}
	]}`)

	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{GlobalDataDir: globalDir})
	if err != nil {
		t.Fatalf("DiscoverProjects: %v", err)
	}

	if len(projects) != 1 || projects[0].Path != "/repo/future" {
		t.Fatalf("projects = %+v, want the entry despite unknown keys", projects)
	}
}

// TestDiscoverProjectsCLIFallbackEmptyRegistry pins the real-CLI shape for an
// empty registry: `crush projects --json` exits 0 with an empty result, and
// discovery surfaces that as an empty slice without error — through the
// actual exec/fallback path (fakeCLI re-executes this test binary), not the
// registry path.
func TestDiscoverProjectsCLIFallbackEmptyRegistry(t *testing.T) { //nolint:paralleltest // t.Setenv
	globalDir := t.TempDir() // no registry written → the CLI fallback must run

	for name, payload := range map[string]string{
		"empty projects array": `{"projects":[]}`,
		"no output at all":     "",
	} {
		projects, err := DiscoverProjects(context.Background(), DiscoverOptions{
			GlobalDataDir: globalDir,
			CLIFallback:   true,
			CLIBinary:     fakeCLI(t, payload, 0),
		})
		if err != nil {
			t.Fatalf("%s: DiscoverProjects: %v", name, err)
		}

		if len(projects) != 0 {
			t.Fatalf("%s: projects = %+v, want none", name, projects)
		}
	}
}
