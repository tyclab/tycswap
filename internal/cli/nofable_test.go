//go:build linux

// The no-change rule: with no Fable login, no command creates
// the Fable scope and no document gains a field.
package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/settings"
)

// noFableKeyPaths are the JSON key paths v0.15.1 printed for these commands
// on the fixture store, captured from origin/main, with the standing warning
// of list and status: no account of the fixture can take a start. Every
// list row names why it runs Fable or not (fableBy).
var noFableKeyPaths = map[string]string{
	"list --json":                  "accounts accounts[].active accounts[].alias accounts[].disabled accounts[].email accounts[].fableBy accounts[].isOrganization accounts[].logins accounts[].logins.default accounts[].logins.default.ended accounts[].logins.default.rejected accounts[].logins.default.status accounts[].logins.fable accounts[].logins.fable.status accounts[].logins.mythos accounts[].logins.mythos.status accounts[].mythosSessions accounts[].number accounts[].organizationName accounts[].organizationUuid accounts[].usage accounts[].usageStatus activeAccountNumber schemaVersion startRefusedWarning",
	"status --json":                "active active.email active.isOrganization active.managed active.number active.organizationName active.organizationUuid active.usage active.usageStatus schemaVersion startRefusedWarning totalManagedAccounts",
	"auto --once --json --dry-run": "active active.email active.number detail event headroomPct headroomPct.1 headroomPct.2 headroomPct.3 headroomPct.5 reason schemaVersion threshold ts",
	"switch 2 --json":              "from from.email from.number message reason schemaVersion strategy switched to to.email to.number warnings",
	"switch 2":                     "",
}

// noFableSchemaVersion is each JSON command's schemaVersion: list and status
// carry the no-start mark and the standing warning, the others did not change.
var noFableSchemaVersion = map[string]any{
	"list --json":                  float64(2),
	"status --json":                float64(2),
	"auto --once --json --dry-run": float64(1),
	"switch 2 --json":              float64(1),
}

// jsonDecodeFirst decodes the first JSON document of out into v.
func jsonDecodeFirst(out string, v any) error {
	return json.NewDecoder(strings.NewReader(out)).Decode(v)
}

// keyPaths lists every key path of a JSON document (array elements as []).
func keyPaths(v any, prefix string, out map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			p := k
			if prefix != "" {
				p = prefix + "." + k
			}
			out[p] = true
			keyPaths(child, p, out)
		}
	case []any:
		for _, child := range x {
			keyPaths(child, prefix+"[]", out)
		}
	}
}

// documentKeyPaths is the sorted key paths of every JSON document in out.
func documentKeyPaths(out string) string {
	paths := map[string]bool{}
	dec := json.NewDecoder(strings.NewReader(out))
	for {
		var doc any
		if dec.Decode(&doc) != nil {
			break
		}
		keyPaths(doc, "", paths)
	}
	keys := make([]string, 0, len(paths))
	for k := range paths {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return strings.Join(keys, " ")
}

// withoutLogins is a JSON document without its rows' logins objects, which
// name every lineage on every box; other text as it is.
func withoutLogins(doc string) string {
	var v map[string]any
	if json.Unmarshal([]byte(doc), &v) != nil {
		return compactLogins.ReplaceAllString(doc, "")
	}
	rows, _ := v["accounts"].([]any)
	for _, row := range rows {
		if m, ok := row.(map[string]any); ok {
			delete(m, "logins")
		}
	}
	raw, _ := json.Marshal(v)
	return string(raw)
}

var compactLogins = regexp.MustCompile(`"logins":\{("[a-z]+":\{[^{}]*\},?){3}\},?`)

var volatile = regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?Z?|\d{10}(\.\d+)?`)

func TestNoFableLoginNoChange(t *testing.T) {
	record := os.Getenv("TYCSWAP_NOFABLE_RECORD")
	got := map[string]string{}
	for _, argv := range [][]string{
		{"list", "--json"},
		{"status", "--json"},
		{"auto", "--once", "--json", "--dry-run"},
		{"switch", "2", "--json"},
		{"switch", "2"},
	} {
		name := strings.Join(argv, " ")
		sw := fixtureSwitcher(t)
		if _, err := settings.SetSetting(sw.BackupDir(), "autoswitch.enabled", "true"); err != nil {
			t.Fatal(err)
		}
		useSwitcher(t, sw)
		code, out, errb := runHuman(t, argv...)
		for _, dir := range []string{paths.FableScopeDir(sw.BackupDir()), paths.FableCredentialsDir(sw.BackupDir())} {
			if _, err := os.Stat(dir); !os.IsNotExist(err) {
				t.Errorf("%s: %s exists (%v)", name, dir, err)
			}
		}
		if want := map[string]int{"auto --once --json --dry-run": 2}[name]; code != want {
			t.Errorf("%s: exit %d, want %d (stderr %q)", name, code, want, errb)
		}
		keys := documentKeyPaths(out)
		if want, isJSON := noFableSchemaVersion[name], strings.HasSuffix(name, "--json") || strings.Contains(name, "--json "); isJSON {
			var doc map[string]any
			if err := jsonDecodeFirst(out, &doc); err != nil || doc["schemaVersion"] != want {
				t.Errorf("%s schemaVersion %v, want %v (%v)", name, doc["schemaVersion"], want, err)
			}
		}
		if record == "" && keys != noFableKeyPaths[name] {
			t.Errorf("%s key paths\n got %s\nwant %s", name, keys, noFableKeyPaths[name])
		}
		out = volatile.ReplaceAllString(strings.ReplaceAll(out, sw.Home, "<HOME>"), "<T>")
		errb = volatile.ReplaceAllString(strings.ReplaceAll(errb, sw.Home, "<HOME>"), "<T>")
		got[name] = "=== " + name + " | exit " + strconv.Itoa(code) + " | keys: " + keys + "\n--- stdout\n" + out + "--- stderr\n" + errb
		for _, key := range []string{`"fable"`, `"fableAccountNumber"`, `"fableLogin"`, `"store"`} {
			if strings.Contains(withoutLogins(out), key) {
				t.Errorf("%s printed %s:\n%s", name, key, out)
			}
		}
	}
	if record != "" {
		var b strings.Builder
		for _, name := range []string{"list --json", "status --json", "auto --once --json --dry-run", "switch 2 --json", "switch 2"} {
			b.WriteString(got[name])
		}
		if err := os.WriteFile(filepath.Clean(record), []byte(b.String()), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
