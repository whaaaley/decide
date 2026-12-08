package decisions

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/BurntSushi/toml"
)

const FileName = "decisions.toml"

// The log format version this decide reads.
const Version = 1

type Log struct {
	Keys      []string
	Unclaimed []string
	Ignore    []string
	Decisions []Decision
}

type Decision struct {
	ID              string
	Files           []string
	Supersedes      string
	SupersededBy    string
	RequiresText    []string
	ForbidsText     []string
	RequiresPattern []string
	ForbidsPattern  []string
	Sets            map[string]any
	Caps            map[string]any
	Floors          map[string]any
}

// Active reports whether no decision supersedes this one.
func (d Decision) Active() bool {
	return d.SupersededBy == ""
}

// HasClaim reports whether the decision states anything a command can check.
func (d Decision) HasClaim() bool {
	return len(d.RequiresText)+len(d.ForbidsText)+len(d.RequiresPattern)+len(d.ForbidsPattern)+len(d.Sets)+len(d.Caps)+len(d.Floors) > 0
}

// A refusal stops decide before it reads the log's decisions, so the run exits 2.
type Refusal struct {
	Message string
}

func (r Refusal) Error() string {
	return r.Message
}

var topLevel = map[string]bool{"version": true, "keys": true, "unclaimed": true, "ignore": true, "decision": true}

var fields = map[string]bool{
	"id": true, "title": true, "files": true, "decided_by": true, "date": true,
	"supersedes": true, "superseded_by": true, "body": true,
	"requires_text": true, "forbids_text": true, "requires_pattern": true, "forbids_pattern": true,
	"sets": true, "caps": true, "floors": true,
}

var required = []string{"id", "title", "files", "decided_by", "date"}

// Reads the log in dir once, returning it with every schema problem found and the bytes it read, or a Refusal.
func Load(dir string) (Log, []string, []byte, error) {
	text, err := os.ReadFile(filepath.Join(dir, FileName))
	if errors.Is(err, os.ErrNotExist) {
		return Log{}, nil, text, Refusal{"decide: " + FileName + " not found"}
	}
	if err != nil {
		return Log{}, nil, text, err
	}
	raw := map[string]any{}
	if _, err := toml.Decode(string(text), &raw); err != nil {
		var parseError toml.ParseError
		if errors.As(err, &parseError) {
			return Log{}, []string{fmt.Sprintf("%s: line %d: %s", FileName, parseError.Position.Line, parseError.Message)}, text, nil
		}
		return Log{}, []string{FileName + ": " + err.Error()}, text, nil
	}
	version, isInt := raw["version"].(int64)
	if !isInt || version != Version {
		shown := "none"
		if value, present := raw["version"]; present {
			shown = fmt.Sprintf("%#v", value)
		}
		return Log{}, nil, text, Refusal{fmt.Sprintf("decide: %s has version %s, and this decide reads version %d", FileName, shown, Version)}
	}
	var problems []string
	for _, key := range sortedKeys(raw) {
		if !topLevel[key] {
			problems = append(problems, "unknown top-level key "+key)
		}
	}
	log := Log{}
	log.Keys = topList(raw, "keys", &problems)
	log.Unclaimed = topList(raw, "unclaimed", &problems)
	log.Ignore = topList(raw, "ignore", &problems)
	tables, isTables := raw["decision"].([]map[string]any)
	if _, present := raw["decision"]; present && !isTables {
		problems = append(problems, "decision must be an array of [[decision]] tables")
	}
	for index, table := range tables {
		log.Decisions = append(log.Decisions, readDecision(index, table, &problems))
	}
	return log, problems, text, nil
}

func topList(raw map[string]any, key string, problems *[]string) []string {
	value, present := raw[key]
	if !present {
		*problems = append(*problems, "missing top-level "+key)
		return nil
	}
	list, ok := stringList(value)
	if !ok {
		*problems = append(*problems, "top-level "+key+" must be an array of strings")
	}
	return list
}

func readDecision(index int, table map[string]any, problems *[]string) Decision {
	id, _ := table["id"].(string)
	name := id
	if name == "" {
		name = fmt.Sprintf("decision %d", index+1)
	}
	report := func(message string) {
		*problems = append(*problems, name+": "+message)
	}
	for _, key := range sortedKeys(table) {
		if !fields[key] {
			report("unknown key " + key)
		}
	}
	for _, key := range required {
		if _, present := table[key]; !present {
			report("missing " + key)
		}
	}
	text := func(key string) string {
		value, present := table[key]
		if !present {
			return ""
		}
		s, ok := value.(string)
		if !ok {
			report(key + " must be a string")
		}
		return s
	}
	list := func(key string) []string {
		value, present := table[key]
		if !present {
			return nil
		}
		items, ok := stringList(value)
		if !ok {
			report(key + " must be an array of strings")
		}
		return items
	}
	numbers := func(key string) map[string]any {
		value, present := table[key]
		if !present {
			return nil
		}
		inline, ok := value.(map[string]any)
		if !ok {
			report(key + " must be a table of numbers")
			return nil
		}
		for setting, raw := range inline {
			switch raw.(type) {
			case int64, float64:
			default:
				report(key + " " + setting + " must be a number")
			}
		}
		return inline
	}
	text("title")
	text("decided_by")
	text("body")
	if _, present := table["id"]; present {
		text("id")
	}
	if value, present := table["date"]; present {
		// The parser decodes a bare TOML date as a time in a zone named date-local.
		if date, ok := value.(time.Time); !ok || date.Location().String() != "date-local" {
			report("date must be a TOML date")
		}
	}
	decision := Decision{
		ID:              id,
		Files:           list("files"),
		Supersedes:      text("supersedes"),
		SupersededBy:    text("superseded_by"),
		RequiresText:    list("requires_text"),
		ForbidsText:     list("forbids_text"),
		RequiresPattern: list("requires_pattern"),
		ForbidsPattern:  list("forbids_pattern"),
		Caps:            numbers("caps"),
		Floors:          numbers("floors"),
	}
	if value, present := table["sets"]; present {
		inline, ok := value.(map[string]any)
		if !ok {
			report("sets must be a table")
		}
		decision.Sets = inline
	}
	for _, link := range []string{"supersedes", "superseded_by"} {
		if _, present := table[link]; present && text(link) == "" {
			report(link + " must name a decision")
		}
	}
	if _, present := table["files"]; present && len(decision.Files) == 0 {
		report("files must list at least one glob")
	}
	return decision
}

func stringList(value any) ([]string, bool) {
	items, ok := value.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		s, ok := item.(string)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
