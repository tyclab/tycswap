//go:build linux

package trayview

func (v AuthOverridesView) Any() bool { return len(v.Env) > 0 || len(v.Settings) > 0 }

func (a AccountLogins) Of(lineage string) LoginState {
	switch lineage {
	case LineageFable:
		return a.Fable
	case LineageMythos:
		return a.Mythos
	}
	return a.Default
}

func (l LoginState) Remedy(num string) string {
	if l.Status != LoginNone && l.Status != LoginSignInAgain && !l.Ending() {
		return ""
	}
	if !l.Needed {
		return LoginRemedy([]string{num}) + " --lineage " + l.Lineage
	}
	return LoginRemedy([]string{num})
}

func (c Class) Name() string {
	switch c {
	case ClassSession:
		return FiveHourLabel
	case ClassModel:
		return "model"
	default:
		return SevenDayLabel
	}
}
