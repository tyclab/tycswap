//go:build linux

package api

import (
	"strings"
	"testing"
)

func TestMetersKeepTheDeclaredWindowLength(t *testing.T) {
	data, err := decodeJSON(strings.NewReader(livePlusJSON))
	if err != nil {
		t.Fatal(err)
	}
	m := Meters(data)
	if len(m) != 1 || m[0].Name != "primary" || m[0].DurationS != 604800 || m[0].Pct != 98 ||
		m[0].ResetsAt != "2027-01-22T06:40:00+00:00" {
		t.Fatalf("Plus meters = %+v; want the weekly primary window as reported", m)
	}
	if data, err = decodeJSON(strings.NewReader(rawJSON)); err != nil {
		t.Fatal(err)
	}
	m = Meters(data)
	if len(m) != 2 || m[0].DurationS != 18000 || m[1].Name != "secondary" || m[1].DurationS != 604800 {
		t.Fatalf("Pro meters = %+v", m)
	}
}
