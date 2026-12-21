//go:build linux

// Tests for the accounts that need a Fable sign-in on status, list and start.
package cli

import (
	"reflect"
	"strings"
	"testing"
)

// roomInPool is poolAtFableLimit with Fable room on 3, a Fable login in the
// pool: no Fable-room hint, and 1 and 4 without a Fable login.
var roomInPool = withUsage(poolAtFableLimit, "3", [3]float64{10, 20, 10})

// everyLogin is roomInPool with a Fable login on every account.
var everyLogin = func() fableTickFixture {
	fx := roomInPool
	fx.logins = []string{"1", "2", "3", "4"}
	return fx
}()

const signIn14 = "Accounts 1 and 4 need a Fable sign-in: tycswap login"

// The start notices for the accounts that need a Fable sign-in in the
// fixtures of the Fable start tests.
const (
	signIn14Notice  = "tycswap start: " + signIn14 + "\n"
	signIn34Notice  = "tycswap start: Accounts 3 and 4 need a Fable sign-in: tycswap login\n"
	signIn134Notice = "tycswap start: Accounts 1, 3 and 4 need a Fable sign-in: tycswap login\n"
)

// fableLoginLines is every line of out that names accounts without a Fable
// login: the Fable-room hint or the sign-in sentence.
func fableLoginLines(out string) string {
	var named []string
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "Fable sign-in") || strings.Contains(line, "Fable room but no Fable login") {
			named = append(named, strings.TrimSpace(line))
		}
	}
	return strings.Join(named, "\n")
}

// jsonNums is nums as decoded JSON: nil for none.
func jsonNums(nums ...float64) any {
	if len(nums) == 0 {
		return nil
	}
	out := []any{}
	for _, n := range nums {
		out = append(out, n)
	}
	return out
}

// status and list name the accounts that need a Fable sign-in where the Fable-room
// hint would be, unless that hint is printed; their JSON carries the set
// beside the hint's field, each on its own.
func TestFableSignInIsNamedOnStatusAndList(t *testing.T) {
	for _, tc := range []struct {
		name         string
		fx           fableTickFixture
		signIn, room any
		line         string
	}{
		{"a gap, room in the pool", roomInPool, jsonNums(1, 4), nil, signIn14},
		{"no Fable login has room", poolAtFableLimit, jsonNums(1, 4), jsonNums(1), fableRoomHintFor("1")},
		{"no gap", everyLogin, nil, nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.fx.build(t)
			code, out, errb := runSub(t, "status", "--json")
			fable, _ := decodeJSON(t, out)["fable"].(map[string]any)
			if code != 0 || fable == nil {
				t.Fatalf("status --json: code=%d %s %s", code, out, errb)
			}
			if got := fable["withoutLogin"]; !reflect.DeepEqual(got, tc.signIn) {
				t.Errorf("status --json: fable.withoutLogin=%v, want %v", got, tc.signIn)
			}
			if got := fable["roomWithoutLogin"]; !reflect.DeepEqual(got, tc.room) {
				t.Errorf("status --json: fable.roomWithoutLogin=%v, want %v", got, tc.room)
			}
			code, out, errb = runSub(t, "list", "--json")
			payload := decodeJSON(t, out)
			if code != 0 {
				t.Fatalf("list --json: code=%d %s", code, errb)
			}
			if got := payload["fableWithoutLogin"]; !reflect.DeepEqual(got, tc.signIn) {
				t.Errorf("list --json: fableWithoutLogin=%v, want %v", got, tc.signIn)
			}
			if got := payload["fableRoomWithoutLogin"]; !reflect.DeepEqual(got, tc.room) {
				t.Errorf("list --json: fableRoomWithoutLogin=%v, want %v", got, tc.room)
			}
			for _, argv := range [][]string{{"status"}, {"list"}} {
				_, human, _ := runHuman(t, argv...)
				if got := fableLoginLines(human); got != tc.line {
					t.Errorf("%s: lines naming accounts without a Fable login %q, want %q:\n%s", argv[0], got, tc.line, human)
				}
			}
			_, human, _ := runHuman(t, "status")
			lines := strings.Split(human, "\n")
			for i, line := range lines {
				if strings.HasPrefix(line, "Fable store: ") && tc.line != "" && (i+1 == len(lines) || lines[i+1] != tc.line) {
					t.Errorf("status: the line under the Fable store line is not %q:\n%s", tc.line, human)
				}
			}
		})
	}
}
