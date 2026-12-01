package crushdata

import (
	"path/filepath"
	"testing"
)

func TestParseProjectsOutput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		raw     string
		want    int
		wantErr bool
	}{
		{name: "nil input", raw: "", want: 0},
		{name: "json null", raw: `null`, want: 0},
		{name: "empty projects", raw: `{"projects":[]}`, want: 0},
		{
			name: "valid",
			raw:  `{"projects":[{"path":"/foo","data_dir":"/bar","last_accessed":"2026-01-01T00:00:00Z"}]}`,
			want: 1,
		},
		{name: "malformed", raw: `{"projects":`, wantErr: true},
		{name: "wrong shape", raw: `[]`, wantErr: true},
		{
			name: "log noise around payload",
			raw:  "INFO starting\n" + `{"projects":[]}` + "\nWARN done\n",
			want: 0,
		},
		{name: "noise without any object", raw: "no json here at all\n", wantErr: true},
		{name: "noise with stray braces only", raw: "loaded {config} from disk\n", wantErr: true},
		{
			name: "brace inside JSON string value",
			raw:  `{"projects":[{"path":"/repo/{name}","data_dir":"/d","last_accessed":"2026-01-01T00:00:00Z"}]}`,
			want: 1,
		},
		{
			name: "closing brace inside JSON string with noise",
			raw:  "INFO starting\n" + `{"projects":[{"path":"test}","data_dir":"/d","last_accessed":"x"}]}` + "\n",
			want: 1,
		},
		{
			name: "brace in trailing noise after payload",
			raw:  "INFO starting\n" + `{"projects":[]}` + "\nWARN cache {flushed}\n",
			// extractJSONObject spans to the LAST '}', so brace-bearing
			// trailing noise extends the substring past the payload and
			// json.Unmarshal rejects it — the documented limitation.
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			projects, err := ParseProjectsOutput([]byte(tt.raw))
			if tt.wantErr {
				if err == nil {
					t.Fatalf("err = nil, want error")
				}

				return
			}

			if err != nil {
				t.Fatalf("ParseProjectsOutput: %v", err)
			}

			if len(projects) != tt.want {
				t.Fatalf("projects = %d, want %d", len(projects), tt.want)
			}
		})
	}
}

func TestParseTimeTolerance(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  string
		want bool // want zero time
	}{
		{name: "empty", raw: "", want: true},
		{name: "garbage", raw: "not-a-time", want: true},
		{name: "valid nano", raw: "2026-08-15T18:01:14.491439042Z", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := parseTime(tt.raw).IsZero(); got != tt.want {
				t.Fatalf("parseTime(%q).IsZero() = %v, want %v", tt.raw, got, tt.want)
			}
		})
	}
}

// TestWindowsLocalAppData pins the Windows fallback resolution: LOCALAPPDATA
// wins when set; otherwise it is derived from USERPROFILE. The function only
// reads environment variables, so the pin runs on every platform.
func TestWindowsLocalAppData(t *testing.T) {
	t.Setenv("LOCALAPPDATA", `C:\Users\me\AppData\Local`)

	if got := windowsLocalAppData(); got != `C:\Users\me\AppData\Local` {
		t.Fatalf("windowsLocalAppData = %q, want LOCALAPPDATA verbatim", got)
	}

	t.Setenv("LOCALAPPDATA", "")
	t.Setenv("USERPROFILE", `C:\Users\me`)

	want := `C:\Users\me` + string(filepath.Separator) + "AppData" + string(filepath.Separator) + "Local"
	if got := windowsLocalAppData(); got != want {
		t.Fatalf("windowsLocalAppData = %q, want %q derived from USERPROFILE", got, want)
	}

	t.Setenv("USERPROFILE", "")

	if got := windowsLocalAppData(); got != "" {
		t.Fatalf("windowsLocalAppData = %q, want empty when nothing resolves", got)
	}
}

func TestGlobalDataDir(t *testing.T) {
	t.Setenv("CRUSH_GLOBAL_DATA", "/custom/global")

	if got := GlobalDataDir(); got != "/custom/global" {
		t.Fatalf("GlobalDataDir = %q, want /custom/global", got)
	}
}
