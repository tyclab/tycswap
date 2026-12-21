//go:build linux

// Tests that a session placement decided inside the move guard asks for no
// lock the guard holds and decides on complete inputs, that the empty
// credential the nested read gave changed no decision, and that the store
// lock still covers the reads inside the guard.
package cli

import (
	"fmt"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/reporting"
)

// startView is what a Fable start snapshot says: the inputs start's decision
// takes, its answer, and each account's usage entry as its sentinel and
// whether it has a reading to decide on.
type startView struct {
	Marked, Candidates                      []string
	Current                                 string
	CurrentDisabled, CurrentMarked, Enabled bool
	Model                                   string
	ToDefault                               bool
	Err                                     string
	Entries                                 map[string]string
}

func viewStart(snap autoswitch.StartSnapshot, toDefault bool, err error) startView {
	v := startView{Marked: snap.Marked, Candidates: snap.Candidates, Current: snap.Current, CurrentDisabled: snap.CurrentDisabled,
		CurrentMarked: snap.CurrentMarked, Enabled: snap.Settings.Enabled, ToDefault: toDefault, Entries: map[string]string{}}
	if snap.Settings.Model != nil {
		v.Model = *snap.Settings.Model
	}
	if err != nil {
		v.Err = err.Error()
	}
	for num, e := range snap.Entries {
		v.Entries[num] = fmt.Sprintf("%s/%t", e.Sentinel, e.DecisionValue() != nil)
	}
	return v
}

// outsideStart is the Fable start snapshot read outside any guard.
func outsideStart(sw *core.Switcher) startView {
	return viewStart(fableStartsOnDefault(sw, ""))
}

// decisions is every answer a session placement takes from what does not
// depend on the session (the Fable start snapshot, the Fable room rule, the
// Mythos move placement) and each destination's for each session.
type decisions struct {
	Start      startView
	Room       string
	Mythos     string
	Placements map[string]string
}

func decide(sw *core.Switcher, sessions map[string]reporting.SessionLink) decisions {
	d := decisions{Start: outsideStart(sw), Placements: map[string]string{}}
	toDefault, notice, hinted := fableSessionOnDefault(sw.Store)
	d.Room = fmt.Sprintf("%v %q %v", toDefault, notice, hinted)
	target, err := mythosMovePlacement(placementFor(sw.Store, false).view)
	d.Mythos = fmt.Sprintf("%+v %v", target, err)
	for name, rec := range sessions {
		auto := reporting.SessionLoginForFamily(rec.Family)
		d.Placements[name+" automatic"] = destination(sw, rec, auto, rec.Family, false)
		for _, dest := range []string{"mythos", "fable", "default"} {
			d.Placements[name+" use "+dest] = destination(sw, rec, dest, explicitSessionModel(dest, rec.Family), true)
		}
	}
	return d
}

func destination(sw *core.Switcher, rec reporting.SessionLink, dest, model string, explicit bool) string {
	target, identity, err := sessionDestination(placementFor(sw.Store, false), &rec, dest, model, explicit)
	return fmt.Sprintf("%+v %s %v", target, identity, err)
}
