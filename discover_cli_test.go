package crushdata

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
)

// fakeCLIEnv marks the process as a fake-CLI child (set by fakeCLI in the
// parent); the payload and exit code travel in sibling variables.
const (
	fakeCLIEnv        = "GO_CRUSH_DATA_FAKE_CLI"
	fakeCLIPayloadEnv = fakeCLIEnv + "_PAYLOAD"
	fakeCLIExitEnv    = fakeCLIEnv + "_EXIT"
)

// TestMain doubles as the fake CLI. DiscoverProjects execs the path fakeCLI
// returns — this very test binary — so the child re-enters TestMain, sees
// the marker env var, prints the requested payload to stderr, and exits
// with the requested code, never reaching m.Run.
//
// Decision (2026-08-16): re-exec the test binary instead of `go build`-ing
// a testdata helper — no toolchain invocation inside tests, no second
// binary to keep cross-platform, and argv needs no changes because the
// payload rides in env vars.
func TestMain(m *testing.M) {
	if os.Getenv(fakeCLIEnv) != "" {
		_, _ = os.Stderr.WriteString(os.Getenv(fakeCLIPayloadEnv))

		code := 0

		if s := os.Getenv(fakeCLIExitEnv); s != "" {
			if parsed, err := strconv.Atoi(s); err == nil {
				code = parsed
			}
		}

		os.Exit(code)
	}

	os.Exit(m.Run())
}

// fakeCLI configures the test binary itself (via TestMain) to stand in for
// the crush CLI: it prints payload to stderr — the stream the real CLI
// uses — and exits with the given code; exitCode != 0 pins the CLI-fallback
// error path (partial JSON printed, then failure). Re-execing the test
// binary instead of writing a /bin/sh script keeps the fixture
// cross-platform: Windows has no /bin/sh, which is why these tests used to
// skip there and the v0.2.0 Windows breakage went unnoticed until a tagged
// release. Payload and exit code travel in process env vars (t.Setenv), so
// tests using fakeCLI must not call t.Parallel.
func fakeCLI(t *testing.T, payload string, exitCode int) string {
	t.Helper()

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv(fakeCLIEnv, "1")
	t.Setenv(fakeCLIPayloadEnv, payload)
	t.Setenv(fakeCLIExitEnv, strconv.Itoa(exitCode))

	return exe
}

func TestDiscoverProjectsCLIFallback(t *testing.T) { //nolint:paralleltest // t.Setenv
	globalDir := t.TempDir()
	dataDir := t.TempDir()
	makeProjectDB(t, dataDir)

	payload := `{"projects":[{"path":"/repo/cli","data_dir":` + jsonString(
		dataDir,
	) + `,"last_accessed":"2026-08-15T12:00:00Z"}]}`

	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{
		GlobalDataDir: globalDir,
		CLIFallback:   true,
		CLIBinary:     fakeCLI(t, payload, 0),
	})
	if err != nil {
		t.Fatalf("DiscoverProjects: %v", err)
	}

	if len(projects) != 1 || projects[0].Path != "/repo/cli" {
		t.Fatalf("projects = %+v, want the CLI-discovered project", projects)
	}
}

// TestDiscoverProjectsCLIFallbackToleratesLogNoise pins the real-world CLI
// contract: the crush CLI may print log or warning lines around its JSON
// payload on stderr; discovery must still decode the payload.
func TestDiscoverProjectsCLIFallbackToleratesLogNoise(t *testing.T) { //nolint:paralleltest // t.Setenv
	globalDir := t.TempDir()
	dataDir := t.TempDir()
	makeProjectDB(t, dataDir)

	payload := "INFO crush v0.9.0 starting\n" +
		`{"projects":[{"path":"/repo/cli","data_dir":` + jsonString(dataDir) + `,"last_accessed":"2026-08-15T12:00:00Z"}]}` +
		"\nWARN deprecated flag --json\n"

	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{
		GlobalDataDir: globalDir,
		CLIFallback:   true,
		CLIBinary:     fakeCLI(t, payload, 0),
	})
	if err != nil {
		t.Fatalf("DiscoverProjects: %v", err)
	}

	if len(projects) != 1 || projects[0].Path != "/repo/cli" {
		t.Fatalf("projects = %+v, want the CLI-discovered project", projects)
	}
}

// TestDiscoverProjectsUnreadableRegistryFallsBackToCLI pins the fallback
// trigger: a registry that exists but cannot be read (permissions) falls
// through to the CLI exactly like a missing one. POSIX-only by premise:
// chmod-000 makes a file unreadable on unix systems, while Windows ignores
// file modes for reads, and root reads chmod-000 files regardless.
func TestDiscoverProjectsUnreadableRegistryFallsBackToCLI(t *testing.T) { //nolint:paralleltest // t.Setenv
	if runtime.GOOS == "windows" {
		t.Skip("chmod-000 unreadability is a POSIX premise; Windows ignores file modes for reads")
	}

	if os.Geteuid() == 0 {
		t.Skip("running as root: chmod-000 files are still readable")
	}

	globalDir := t.TempDir()
	dataDir := t.TempDir()
	makeProjectDB(t, dataDir)

	registryPath := filepath.Join(globalDir, RegistryName)
	if err := os.WriteFile(registryPath, []byte(`{"projects":[]}`), 0o000); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.Chmod(registryPath, 0o600) })

	dataDirJSON := jsonString(dataDir)
	payload := `{"projects":[{"path":"/repo/cli","data_dir":` + dataDirJSON +
		`,"last_accessed":"2026-08-15T12:00:00Z"}]}`

	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{
		GlobalDataDir: globalDir,
		CLIFallback:   true,
		CLIBinary:     fakeCLI(t, payload, 0),
	})
	if err != nil {
		t.Fatalf("DiscoverProjects: %v", err)
	}

	if len(projects) != 1 || projects[0].Path != "/repo/cli" {
		t.Fatalf("projects = %+v, want the CLI-discovered project", projects)
	}
}

func TestDiscoverProjectsCLIFailure(t *testing.T) {
	t.Parallel()

	_, err := DiscoverProjects(context.Background(), DiscoverOptions{
		GlobalDataDir: t.TempDir(),
		CLIFallback:   true,
		CLIBinary:     "/nonexistent/crush-binary",
	})
	if err == nil {
		t.Fatal("err = nil, want exec failure")
	}
}

// TestDiscoverProjectsCLIExitNonzeroWithPartialJSON pins the error path: a
// CLI that exits nonzero after printing partial JSON to stderr must surface
// as an error, not silently return the partial payload's projects.
func TestDiscoverProjectsCLIExitNonzeroWithPartialJSON(t *testing.T) { //nolint:paralleltest // t.Setenv
	globalDir := t.TempDir()

	payload := `{"projects":[{"path":"/repo/partial","data_dir":"/nonexistent","last_accessed":"x"}`

	_, err := DiscoverProjects(context.Background(), DiscoverOptions{
		GlobalDataDir: globalDir,
		CLIFallback:   true,
		CLIBinary:     fakeCLI(t, payload, 1),
	})
	if err == nil {
		t.Fatal("err = nil, want exit-nonzero error (partial JSON must not silently succeed)")
	}
}
