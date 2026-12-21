//go:build linux

package cli

import (
	"slices"
	"testing"
)

// The model a Claude start names, when it is the bare family word mythos,
// becomes Claude Mythos' model id: Claude Code has no such alias and sends an
// unknown word as the model.
func TestMythosModelWordBecomesItsModelID(t *testing.T) {
	for _, tc := range []struct{ args, want []string }{
		{[]string{"claude", "--model", "mythos"}, []string{"claude", "--model", nativeMythosModel}},
		{[]string{"claude", "--resume", "id", "--model", "Mythos"}, []string{"claude", "--resume", "id", "--model", nativeMythosModel}},
		{[]string{"claude", "--model=MYTHOS"}, []string{"claude", "--model=" + nativeMythosModel}},
		{[]string{"claude", "--model", "mythos[1m]"}, []string{"claude", "--model", nativeMythosModel + "[1m]"}},
		{[]string{"claude", "--model=Mythos[1m]", "-p", "hi"}, []string{"claude", "--model=" + nativeMythosModel + "[1m]", "-p", "hi"}},
		{[]string{"claude", "--model", "opus", "--model", "mythos"}, []string{"claude", "--model", "opus", "--model", nativeMythosModel}},
		// Only the model the start names, the last before "--", is replaced.
		{[]string{"claude", "--model", "mythos", "--model", "opus"}, nil},
		{[]string{"claude", "--", "--model", "mythos"}, nil},
		{[]string{"claude", "--model", nativeMythosModel}, nil},
		{[]string{"claude", "--model", "claude-mythos"}, nil},
		{[]string{"claude", "--model", "mythos-5-2"}, nil},
		{[]string{"claude", "--model", "us.anthropic.mythos"}, nil},
		{[]string{"claude", "--model", "opus"}, nil},
		{[]string{"claude", "--model", "fable[1m]"}, nil},
		{[]string{"claude", "-p", "mythos"}, nil},
		{[]string{"claude", "--model"}, nil},
		{[]string{"claude"}, nil},
	} {
		want := tc.want
		if want == nil {
			want = tc.args
		}
		in := slices.Clone(tc.args)
		if got := withMythosModelID(in); !slices.Equal(got, want) || !slices.Equal(in, tc.args) {
			t.Errorf("%q gave %q and left the input %q; want %q and the input unchanged", tc.args, got, in, want)
		}
	}
}
