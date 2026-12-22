//go:build linux

// Tests for the read-only quarantine reader (ReadQuarantineEntries) and the
// StatePath helper.

package autoswitch

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestReadQuarantineEntries(t *testing.T) {
	cases := []struct {
		name    string
		write   bool   // false → no file on disk (missing-file case)
		content string // file body when write is true
		want    map[string]QuarantineEntry
	}{
		{name: "missing file", write: false, want: map[string]QuarantineEntry{}},
		{name: "invalid JSON", write: true, content: "{not json", want: map[string]QuarantineEntry{}},
		{name: "non-object top level", write: true, content: `[1,2,3]`, want: map[string]QuarantineEntry{}},
		{name: "no quarantine key", write: true,
			content: `{"schemaVersion":1,"lastSwitchAt":123}`, want: map[string]QuarantineEntry{}},
		{name: "quarantine not an object", write: true,
			content: `{"quarantine":"nope"}`, want: map[string]QuarantineEntry{}},
		{
			name:  "entries with and without reason",
			write: true,
			content: `{"schemaVersion":1,"quarantine":{` +
				`"2":{"email":"b@x","reason":"invalid_grant","at":"2026-09-19T10:00:00Z"},` +
				`"3":{"email":"c@x"},` +
				`"4":{"email":"d@x","reason":""}}}`,
			want: map[string]QuarantineEntry{"2": {Email: "b@x", Reason: "invalid_grant", At: "2026-09-19T10:00:00Z"},
				"3": {Email: "c@x"}, "4": {Email: "d@x"}},
		},
		{
			name:    "non-object entry still counts as quarantined",
			write:   true,
			content: `{"quarantine":{"5":true,"6":{"reason":"identity-conflict"}}}`,
			want:    map[string]QuarantineEntry{"5": {}, "6": {Reason: "identity-conflict"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), StateFilename)
			if tc.write {
				if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			got := ReadQuarantineEntries(path)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("ReadQuarantineEntries = %#v, want %#v", got, tc.want)
			}
			// The reader and the engine's exclusion agree on the slots.
			set := quarantinedSet(readStateFile(path))
			for num := range got {
				if !set[num] {
					t.Errorf("the engine does not exclude slot %s", num)
				}
			}
			if len(set) != len(got) {
				t.Errorf("reader slots %v, exclusion set %v", got, set)
			}
		})
	}
}

// TestStatePathJoin pins that the exported path helper joins under the backup
// dir the same way the engine defaults e.statePath, so the reader and the engine
// never target different files.
func TestStatePathJoin(t *testing.T) {
	dir := t.TempDir()
	if got, want := StatePath(dir), filepath.Join(dir, StateFilename); got != want {
		t.Fatalf("StatePath = %q, want %q", got, want)
	}
}
