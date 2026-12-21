//go:build linux

package cli

import (
	"encoding/json"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/tray"
	"github.com/tyclab/tycswap/internal/web"
)

func TestTrayAccountOrderMatchesDashboard(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is required to compare with the dashboard's account table")
	}
	data, err := exec.Command(node, "../web/testdata/ranking.cjs", "../web/static/app.js", "--tray-orders").CombinedOutput()
	if err != nil {
		t.Fatalf("dashboard order: %v\n%s", err, data)
	}
	var fixtures struct {
		Now   time.Time
		Cases []struct {
			Name  string
			State web.State
			Order []string
		}
	}
	if err := json.Unmarshal(data, &fixtures); err != nil {
		t.Fatal(err)
	}
	for _, f := range fixtures.Cases {
		t.Run(f.Name, func(t *testing.T) {
			sh, _, _ := newTestShell(t)
			var panelKeys, menuKeys []string
			for _, row := range sh.panelAt(f.State, fixtures.Now).Rows {
				panelKeys = append(panelKeys, row.ID)
			}
			if !slices.Equal(panelKeys, f.Order) {
				t.Errorf("panel %v, dashboard %v", panelKeys, f.Order)
			}
			addMenuRow := func(it tray.Item) {
				if key, ok := strings.CutPrefix(it.ID, "switch:"); ok && !slices.Contains(menuKeys, key) {
					menuKeys = append(menuKeys, key)
				}
			}
			for _, it := range sh.menu(f.State) {
				addMenuRow(it)
				for _, child := range it.Children {
					addMenuRow(child)
				}
			}
			if !slices.Equal(menuKeys, f.Order) {
				t.Errorf("menu %v, dashboard %v", menuKeys, f.Order)
			}
		})
	}
}
