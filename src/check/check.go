package check

import (
	"fmt"
	"math"
	"math/big"
	"reflect"
	"regexp"
	"strings"

	"github.com/whaaaley/decide/src/decisions"
	"github.com/whaaaley/decide/src/files"
)

var idPattern = regexp.MustCompile(`^D-\d{4}$`)

// Lists every consistency problem in the log over the given project files, and the active decisions with no claim.
func Run(log decisions.Log, paths []string) ([]string, []string) {
	var problems []string
	byID := map[string][]decisions.Decision{}
	for _, d := range log.Decisions {
		byID[d.ID] = append(byID[d.ID], d)
	}
	keys := set(log.Keys)
	unclaimed := set(log.Unclaimed)
	governed := map[string][]string{}

	reported := map[string]bool{}
	for _, d := range log.Decisions {
		if count := len(byID[d.ID]); count > 1 && !reported[d.ID] {
			reported[d.ID] = true
			problems = append(problems, fmt.Sprintf("%s: used by %d decisions", d.ID, count))
		}
		if !idPattern.MatchString(d.ID) {
			problems = append(problems, fmt.Sprintf("%q: id must be D- and four digits", d.ID))
		}
		for _, glob := range d.Files {
			matched := false
			for _, path := range paths {
				if files.Match(glob, path) {
					matched = true
					governed[d.ID] = append(governed[d.ID], path)
				}
			}
			if !matched {
				problems = append(problems, d.ID+": "+glob+" matches no file")
			}
		}
		for _, p := range append(append([]string{}, d.RequiresPattern...), d.ForbidsPattern...) {
			if _, err := regexp.Compile("(?m)" + p); err != nil {
				problems = append(problems, fmt.Sprintf("%s: pattern %q does not compile: %v", d.ID, p, err))
			}
		}
		for _, key := range settingKeys(d) {
			if !keys[key] {
				problems = append(problems, d.ID+": setting key "+key+" is not in keys")
			}
		}
		problems = append(problems, linkProblem(d, "supersedes", d.Supersedes, byID, func(o decisions.Decision) string { return o.SupersededBy })...)
		problems = append(problems, linkProblem(d, "superseded_by", d.SupersededBy, byID, func(o decisions.Decision) string { return o.Supersedes })...)
	}

	var active []decisions.Decision
	var noClaim []string
	for _, d := range log.Decisions {
		if !d.Active() {
			continue
		}
		active = append(active, d)
		if d.HasClaim() {
			continue
		}
		noClaim = append(noClaim, d.ID)
		if !unclaimed[d.ID] {
			problems = append(problems, d.ID+": an active decision needs a claim, or its id in unclaimed")
		}
	}

	for i, a := range active {
		for _, b := range active[i+1:] {
			shared := intersect(governed[a.ID], governed[b.ID])
			if len(shared) > 0 && conflict(a, b) {
				problems = append(problems, fmt.Sprintf("Conflict: %s and %s cannot both hold on %s", a.ID, b.ID, strings.Join(shared, ", ")))
			}
		}
	}
	return problems, noClaim
}

// Reports a link naming no decision, or a decision that does not state the opposite link back.
func linkProblem(d decisions.Decision, field, target string, byID map[string][]decisions.Decision, back func(decisions.Decision) string) []string {
	if target == "" {
		return nil
	}
	if target == d.ID {
		return []string{fmt.Sprintf("%s: %s names the decision itself", d.ID, field)}
	}
	others := byID[target]
	if len(others) == 0 {
		return []string{fmt.Sprintf("%s: %s names %s, which is no decision", d.ID, field, target)}
	}
	if back(others[0]) != d.ID {
		return []string{fmt.Sprintf("%s: %s names %s, which does not name %s back", d.ID, field, target, d.ID)}
	}
	return nil
}

func settingKeys(d decisions.Decision) []string {
	var keys []string
	for key := range d.Sets {
		keys = append(keys, key)
	}
	for key := range d.Caps {
		keys = append(keys, key)
	}
	for key := range d.Floors {
		keys = append(keys, key)
	}
	return keys
}

// Reports whether two decisions hold claims no file could satisfy together.
func conflict(a, b decisions.Decision) bool {
	if overlaps(a.RequiresText, b.ForbidsText) || overlaps(b.RequiresText, a.ForbidsText) {
		return true
	}
	if overlaps(a.RequiresPattern, b.ForbidsPattern) || overlaps(b.RequiresPattern, a.ForbidsPattern) {
		return true
	}
	return settingsConflict(a, b) || settingsConflict(b, a)
}

// Checks a's settings against b's: two different fixed values, or a fixed value or floor outside b's bounds.
func settingsConflict(a, b decisions.Decision) bool {
	for key, value := range a.Sets {
		if other, present := b.Sets[key]; present && !reflect.DeepEqual(other, value) {
			return true
		}
		if cap, present := b.Caps[key]; present && !atMost(value, cap) {
			return true
		}
		if floor, present := b.Floors[key]; present && !atMost(floor, value) {
			return true
		}
	}
	for key, floor := range a.Floors {
		if cap, present := b.Caps[key]; present && !atMost(floor, cap) {
			return true
		}
	}
	return false
}

// Reports whether low is a number no greater than high, comparing integers and floats exactly.
func atMost(low, high any) bool {
	lowNumber, lowOK := exact(low)
	highNumber, highOK := exact(high)
	return lowOK && highOK && lowNumber.Cmp(highNumber) <= 0
}

// Holds an integer or a float with no rounding, refusing NaN, which orders against nothing.
func exact(value any) (*big.Float, bool) {
	switch number := value.(type) {
	case int64:
		return new(big.Float).SetInt64(number), true
	case float64:
		if math.IsNaN(number) {
			return nil, false
		}
		return new(big.Float).SetFloat64(number), true
	}
	return nil, false
}

func overlaps(a, b []string) bool {
	in := set(b)
	for _, item := range a {
		if in[item] {
			return true
		}
	}
	return false
}

func intersect(a, b []string) []string {
	in := set(b)
	var out []string
	for _, item := range a {
		if in[item] {
			out = append(out, item)
			in[item] = false
		}
	}
	return out
}

func set(items []string) map[string]bool {
	out := make(map[string]bool, len(items))
	for _, item := range items {
		out[item] = true
	}
	return out
}
