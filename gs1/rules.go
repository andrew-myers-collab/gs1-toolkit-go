package gs1

import (
	"fmt"
	"slices"
	"strings"
)

// requires: an AI whose code starts with When needs at least one AI from AnyOf.
// This is a subset of the GS1 association rules (General Specifications 4.14).
var requires = []struct {
	When  string
	AnyOf []string
}{
	{"02", []string{"37"}},
	{"37", []string{"02"}},
	{"10", []string{"01", "02"}},
	{"11", []string{"01", "02"}},
	{"13", []string{"01", "02"}},
	{"15", []string{"01", "02"}},
	{"17", []string{"01", "02"}},
	{"20", []string{"01", "02"}},
	{"21", []string{"01"}},
	{"240", []string{"01", "02"}},
	{"241", []string{"01", "02"}},
	{"31", []string{"01", "02"}}, // trade measures 31nn
	{"32", []string{"01", "02"}}, // trade measures 32nn
	{"33", []string{"00", "01", "02"}},
	{"30", []string{"01", "02"}},
	{"34", []string{"00", "01"}},
	{"7003", []string{"01", "02"}}, // the GS1 table also allows AI 03, which is not supported
}

// invalidPairs are AIs that must not be used together.
var invalidPairs = [][2]string{{"01", "02"}}

// CheckRules checks the association rules and gives one message per broken rule.
func CheckRules(elements []Element) []string {
	has := func(code string) bool {
		return slices.ContainsFunc(elements, func(e Element) bool { return e.Def.Code == code })
	}
	problems := []string{}
	seen := map[string]bool{}
	for i, e := range elements {
		code := e.Def.Code
		if seen[code] {
			continue
		}
		seen[code] = true
		for _, other := range elements[i+1:] {
			if other.Def.Code == code && other.Value != e.Value {
				problems = append(problems, fmt.Sprintf("AI (%s) %s appears twice with different values", code, e.Def.Title))
				break
			}
		}
		for _, r := range requires {
			if !strings.HasPrefix(code, r.When) || slices.ContainsFunc(r.AnyOf, has) {
				continue
			}
			names := make([]string, len(r.AnyOf))
			for k, n := range r.AnyOf {
				names[k] = "(" + n + ")"
			}
			problems = append(problems, fmt.Sprintf("AI (%s) %s requires AI %s", code, e.Def.Title, strings.Join(names, " or ")))
		}
	}
	for _, p := range invalidPairs {
		if has(p[0]) && has(p[1]) {
			problems = append(problems, fmt.Sprintf("AI (%s) and AI (%s) must not be used together", p[0], p[1]))
		}
	}
	return problems
}
