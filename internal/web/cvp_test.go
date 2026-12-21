//go:build linux

package web

import (
	"os/exec"
	"reflect"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/cvp"
	"github.com/tyclab/tycswap/internal/reporting"
)

// A Claude row carries what decided Mythos, the last catalog answer and the
// families it offers, only when there are such.
func TestStateRowCarriesTheCatalog(t *testing.T) {
	at := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	granted := &cvp.Result{Status: cvp.Granted, Tier: "Defense Access", Models: []string{"claude-opus-5-5", "claude-mythos-5-2"}, CheckedAt: at}
	row := accountRow(reporting.AccountSnapshot{Number: "1", Mythos: true, MythosBy: "catalog", FableCapable: true, FableBy: "catalog", CVP: granted, Provider: reporting.ProviderClaude})
	want := map[string]any{"status": "granted", "tier": "Defense Access", "checkedAt": "2026-11-30T12:00:00Z"}
	if !reflect.DeepEqual(row["cvp"], want) || row["mythosBy"] != "catalog" || row["mythos"] != true || row["fableCapable"] != true || row["fableBy"] != "catalog" || !reflect.DeepEqual(row["offered"], []string{"mythos", "opus"}) {
		t.Fatalf("row %v", row)
	}
	unknown := &cvp.Result{Status: cvp.Unknown, Reason: "model catalog: HTTP 503", CheckedAt: at}
	row = accountRow(reporting.AccountSnapshot{Number: "2", MythosBy: "mark", FableBy: "mark", CVP: unknown, Provider: reporting.ProviderClaude})
	if c, _ := row["cvp"].(map[string]any); c["reason"] != "model catalog: HTTP 503" || row["mythosBy"] != "mark" || row["fableBy"] != "mark" || row["fableCapable"] != nil || row["offered"] != nil {
		t.Fatalf("row %v", row)
	}
	for _, plain := range []reporting.AccountSnapshot{
		{Number: "3", Provider: reporting.ProviderClaude},
		{Number: "4", CVP: granted, MythosBy: "catalog", FableCapable: true, FableBy: "catalog", Provider: reporting.ProviderCodex},
	} {
		row := accountRow(plain)
		for _, key := range []string{"cvp", "mythosBy", "offered", "fableCapable", "fableBy"} {
			if _, present := row[key]; present {
				t.Errorf("%s row has %s: %v", plain.Provider, key, row)
			}
		}
	}
}

// The dashboard's CVP chip, over the node harness the Fable page tests use.
func TestDashboardCVPChips(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	if out, err := exec.Command(node, "testdata/fable.cjs", "static/app.js", "cvp").CombinedOutput(); err != nil {
		t.Fatalf("CVP chips: %v\n%s", err, out)
	}
}
