//go:build linux

package cli

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/launch"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
)

type startRowSnapshot struct {
	Exit     int      `json:"exit"`
	Launched bool     `json:"launched"`
	Login    string   `json:"login"`
	Args     []string `json:"args,omitempty"`
	Stderr   []string `json:"stderr"`
}

func startRowEnv(env []string, key string) (string, bool) {
	prefix := key + "="
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			return entry[len(prefix):], true
		}
	}
	return "", false
}

func unsetStartRowEnv(t *testing.T) {
	t.Helper()
	extra := []string{
		"ANTHROPIC_BASE_URL",
		"ANTHROPIC_CUSTOM_HEADERS",
		"ANTHROPIC_MODEL",
		"CLAUDE_CODE_USE_VERTEX",
		"CLAUDE_CODE_USE_BEDROCK",
		"CLAUDE_CODE_USE_FOUNDRY",
		"CONTAINER",
		"container",
	}
	for _, key := range append(extra, append([]string{"CLAUDE_CONFIG_DIR"}, launch.AuthOverrideEnvVars...)...) {
		prev, ok := os.LookupEnv(key)
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if ok {
				_ = os.Setenv(key, prev)
			} else {
				_ = os.Unsetenv(key)
			}
		})
	}
}

func TestStartRowsThatStay(t *testing.T) {
	record := os.Getenv("TYCSWAP_START_ROWS_RECORD") == "1"
	goldenPath := filepath.Join("testdata", "start-v0322.json")

	var want map[string]startRowSnapshot
	if !record {
		raw, err := os.ReadFile(goldenPath)
		if err != nil {
			t.Fatalf("read golden %s: %v", goldenPath, err)
		}
		if err := json.Unmarshal(raw, &want); err != nil {
			t.Fatalf("parse golden %s: %v", goldenPath, err)
		}
	}
	recorded := map[string]startRowSnapshot{}

	type rowCase struct {
		name  string
		argv  []string
		setup func(t *testing.T, root, callerDir string)
	}

	makeWorldWritable := func(t *testing.T, root string) {
		t.Helper()
		if err := os.MkdirAll(root, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(root, 0o777); err != nil {
			t.Fatal(err)
		}
		prev := paths.PrivateRootChmod
		paths.PrivateRootChmod = func(string, os.FileMode) error { return nil }
		t.Cleanup(func() { paths.PrivateRootChmod = prev })
	}

	makeNestedFableLink := func(t *testing.T, root string) {
		t.Helper()
		fableDir := paths.FableStoreDir(root)
		if err := os.MkdirAll(fableDir, 0o700); err != nil {
			t.Fatal(err)
		}
		link, err := reporting.CreateSessionLink(root, fableDir)
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv(secureStorageEnv, link)
		t.Cleanup(func() {
			fableSessionProcess, mythosSessionDir = false, ""
			sessionLinkPath, sessionLinkErr = "", nil
		})
	}

	cases := []rowCase{
		{
			name: "P1",
			argv: []string{"start", "--unknown"},
		},
		{
			name: "P3",
			argv: []string{"start", "--mythos", "claude"},
		},
		{
			name: "P5",
			argv: []string{"start", "missing-command"},
			setup: func(t *testing.T, _, _ string) {
				startResolve = func(string) (string, error) { return "", exec.ErrNotFound }
			},
		},
		{
			name: "N3_CLAUDE_CONFIG_DIR",
			argv: []string{"start", "--mythos"},
			setup: func(t *testing.T, _, callerDir string) {
				t.Setenv("CLAUDE_CONFIG_DIR", callerDir)
			},
		},
		{
			name: "N3_ANTHROPIC_BASE_URL",
			argv: []string{"start", "--mythos"},
			setup: func(t *testing.T, _, _ string) {
				t.Setenv("ANTHROPIC_BASE_URL", "https://example.com")
			},
		},
		{
			name: "N3_CLAUDE_CODE_USE_VERTEX",
			argv: []string{"start", "--mythos"},
			setup: func(t *testing.T, _, _ string) {
				t.Setenv("CLAUDE_CODE_USE_VERTEX", "1")
			},
		},
		{
			name: "N5_next_refused",
			argv: []string{"start"},
			setup: func(t *testing.T, root, _ string) {
				if err := os.MkdirAll(root, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(root, "next-start.json"), []byte(`{"model":"mythos","id":"row-n5"}`), 0o600); err != nil {
					t.Fatal(err)
				}
				t.Setenv("CLAUDE_CODE_USE_VERTEX", "1")
			},
		},
		{
			name: "N5_model_alias",
			argv: []string{"start", "--", "claude", "--model", "mythos"},
			setup: func(t *testing.T, _, callerDir string) {
				t.Setenv("CLAUDE_CONFIG_DIR", callerDir)
			},
		},
		{
			name: "O1_env",
			argv: []string{"start", "--", "claude", "--model", "opus"},
			setup: func(t *testing.T, _, callerDir string) {
				t.Setenv("CLAUDE_CONFIG_DIR", callerDir)
			},
		},
		{
			name: "O1_bare",
			argv: []string{"start", "--", "claude", "--bare"},
		},
		{
			name: "O2_env",
			argv: []string{"start", "--account", "2", "--", "claude"},
			setup: func(t *testing.T, _, _ string) {
				t.Setenv("ANTHROPIC_API_KEY", "fake-api-key")
			},
		},
		{
			name: "O2_bare",
			argv: []string{"start", "--account", "2", "--", "claude", "--bare"},
		},
		{
			name: "O3_nested_env",
			argv: []string{"start", "--", "claude"},
			setup: func(t *testing.T, root, callerDir string) {
				makeNestedFableLink(t, root)
				t.Setenv("CLAUDE_CONFIG_DIR", callerDir)
			},
		},
		{
			name: "O3_nested_bare",
			argv: []string{"start", "--", "claude", "--bare"},
			setup: func(t *testing.T, root, _ string) {
				makeNestedFableLink(t, root)
			},
		},
		{
			name: "R1",
			argv: []string{"start", "claude"},
			setup: func(t *testing.T, root, _ string) {
				if err := os.MkdirAll(filepath.Dir(root), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(root, []byte("not a directory"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "R2",
			argv: []string{"start", "claude"},
			setup: func(t *testing.T, root, _ string) {
				makeWorldWritable(t, root)
			},
		},
		{
			name: "R8",
			argv: []string{"start", "--", "claude", "--model", "sonnet"},
			setup: func(t *testing.T, root, _ string) {
				makeWorldWritable(t, root)
				roster := `{"sequence":[1],"accounts":{"1":{"email":"a@example.com"}}}`
				if err := os.WriteFile(filepath.Join(root, "sequence.json"), []byte(roster), 0o600); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "R2+R9",
			argv: []string{"start", "--", "claude", "--model", "opus"},
			setup: func(t *testing.T, root, _ string) {
				makeWorldWritable(t, root)
			},
		},
		{
			name: "R3+R9",
			argv: []string{"start", "claude"},
			setup: func(t *testing.T, _, _ string) {
				prev := newSwitcher
				newSwitcher = func(store.Options) (*core.Switcher, error) {
					return nil, errors.New("unavailable")
				}
				t.Cleanup(func() { newSwitcher = prev })
			},
		},
		{
			name: "X4",
			argv: []string{"start", "claude"},
			setup: func(t *testing.T, _, callerDir string) {
				t.Setenv("CLAUDE_CONFIG_DIR", callerDir)
			},
		},
	}

	seen := map[string]bool{}
	for _, tc := range cases {
		tc := tc
		seen[tc.name] = true
		t.Run(tc.name, func(t *testing.T) {
			startTestLaunch(t)
			unsetStartRowEnv(t)

			// Isolate cwd so repo-local .claude/settings*.json cannot interfere.
			origCwd, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			workDir := t.TempDir()
			if err := os.Chdir(workDir); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chdir(origCwd) })

			root := paths.GetBackupRoot()
			home, err := os.UserHomeDir()
			if err != nil {
				t.Fatal(err)
			}
			callerDir := filepath.Join(t.TempDir(), "caller-claude")

			startResolve = func(name string) (string, error) {
				return "/verified/" + filepath.Base(name), nil
			}
			startResolveDefault = func() (string, error) { return "/verified/claude", nil }

			var launched bool
			var execCalls int
			var childArgs, childEnv []string
			startExec = func(_ string, args, env []string) (int, error) {
				execCalls++
				launched = true
				childArgs = append([]string(nil), args...)
				childEnv = append([]string(nil), env...)
				if tc.name == "X4" {
					return 127, os.ErrNotExist
				}
				return 23, nil
			}

			if tc.setup != nil {
				tc.setup(t, root, callerDir)
			}

			code, _, stderr := runCLI(t, tc.argv, false, false)
			if execCalls > 1 {
				t.Fatalf("startExec called %d times, want at most 1", execCalls)
			}

			normalize := func(s string) string {
				s = strings.ReplaceAll(s, root, "$ROOT")
				s = strings.ReplaceAll(s, callerDir, "$CALLER_DIR")
				s = strings.ReplaceAll(s, home, "$HOME")
				return s
			}

			var login string
			if launched {
				var parts []string
				if v, ok := startRowEnv(childEnv, "CLAUDE_CONFIG_DIR"); ok {
					parts = append(parts, "CLAUDE_CONFIG_DIR="+normalize(v))
				}
				if v, ok := startRowEnv(childEnv, secureStorageEnv); ok {
					parts = append(parts, secureStorageEnv+"="+normalize(v))
				}
				if len(parts) == 0 {
					login = "default"
				} else {
					login = strings.Join(parts, "|")
				}
			}

			var normArgs []string
			if launched {
				normArgs = make([]string, len(childArgs))
				for i, a := range childArgs {
					normArgs[i] = normalize(a)
				}
			}

			stderrLines := []string{}
			if stderr != "" {
				trimmed := strings.TrimSuffix(stderr, "\n")
				for _, line := range strings.Split(trimmed, "\n") {
					stderrLines = append(stderrLines, normalize(line))
				}
			}

			got := startRowSnapshot{
				Exit:     code,
				Launched: launched,
				Login:    login,
				Args:     normArgs,
				Stderr:   stderrLines,
			}

			if record {
				recorded[tc.name] = got
				return
			}
			expected, ok := want[tc.name]
			if !ok {
				t.Fatalf("row %s missing from golden %s", tc.name, goldenPath)
			}
			if !reflect.DeepEqual(got, expected) {
				gotJSON, _ := json.MarshalIndent(got, "", "  ")
				wantJSON, _ := json.MarshalIndent(expected, "", "  ")
				t.Fatalf("row %s drifted from v0.32.2 golden:\ngot:\n%s\nwant:\n%s", tc.name, gotJSON, wantJSON)
			}
		})
	}

	if record {
		if err := os.MkdirAll(filepath.Dir(goldenPath), 0o755); err != nil {
			t.Fatal(err)
		}
		raw, err := json.MarshalIndent(recorded, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		raw = append(raw, '\n')
		if err := os.WriteFile(goldenPath, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}

	for name := range want {
		if !seen[name] {
			t.Errorf("golden %s has unexecuted row %s", goldenPath, name)
		}
	}
}
