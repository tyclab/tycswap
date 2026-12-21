//go:build linux

package store

import (
	"slices"
	"strconv"
	"strings"
)

// The families `tycswap models ID --force` names.
const (
	ForceMythos = "mythos"
	ForceFable  = "fable"
)

// ForceFamilies is every family a force can name, in the order --force
// prints them.
var ForceFamilies = []string{ForceMythos, ForceFable}

// ForcedFamilies is what num is forced to serve, in ForceFamilies' order.
func ForcedFamilies(data *SequenceData, num string) []string {
	var out []string
	if MythosForced(data, num) {
		out = append(out, ForceMythos)
	}
	if FableForced(data, num) {
		out = append(out, ForceFable)
	}
	return out
}

// ForceCommand is the one command a hint names to force num to serve
// family: --force sets the whole forced set, so it names num's other force
// too ("tycswap models 3 --force mythos,fable"). Without an account it names
// ID and, while some account is forced to the other family, the joint form.
func ForceCommand(data *SequenceData, num, family string) string {
	if num != "" {
		set := ForcedFamilies(data, num)
		if !slices.Contains(set, family) {
			set = append(set, family)
		}
		slices.SortFunc(set, func(a, b string) int {
			return slices.Index(ForceFamilies, a) - slices.Index(ForceFamilies, b)
		})
		return "tycswap models " + num + " --force " + strings.Join(set, ",")
	}
	command := "tycswap models ID --force " + family
	if data == nil {
		return command
	}
	for _, n := range data.Sequence {
		for _, other := range ForcedFamilies(data, strconv.Itoa(n)) {
			if other != family {
				return command + ", or --force " + strings.Join(ForceFamilies, ",") + " for an account forced to " + familyName(other)
			}
		}
	}
	return command
}

func familyName(family string) string {
	if family == ForceFable {
		return "Fable"
	}
	return "Mythos"
}
