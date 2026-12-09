package decisions

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"

	"github.com/BurntSushi/toml"
)

const FileName = "decisions.toml"

// The log format version this decide reads.
const Version = 2

type Log struct {
	Keys      map[string]Key
	Unclaimed []string
	Ignore    []string
	Decisions []Decision
}

// A setting rules may use: its scope, file or project, and the values it allows, if it lists any.
type Key struct {
	Scope  string
	Values []any
}

// A rule states what value a setting may take.
type Rule struct {
	Key   string
	Op    string
	Value any
}

// A claim states what the governed files hold.
type Claim struct {
	Op    string
	Value string
}

type Decision struct {
	ID           string
	Files        []string
	Except       []string
	Rules        []Rule
	Claims       []Claim
	Supersedes   string
	SupersededBy string
}

// Active reports whether no decision supersedes this one.
func (d Decision) Active() bool {
	return d.SupersededBy == ""
}

// HasClaim reports whether the decision states anything a command can check.
func (d Decision) HasClaim() bool {
	return len(d.Rules)+len(d.Claims) > 0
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
	"id": true, "title": true, "files": true, "except": true, "decided_by": true, "date": true,
	"supersedes": true, "superseded_by": true, "body": true, "rules": true, "claims": true,
}

// Version 1 fields, each named with the version 2 field that replaced it.
var replaced = map[string]string{
	"requires_text": "claims", "forbids_text": "claims", "requires_pattern": "claims", "forbids_pattern": "claims",
	"sets": "rules", "caps": "rules", "floors": "rules",
}

// The operators a rule may use, each with the value it takes.
var ruleOps = map[string]string{
	"=": "single", "!=": "single", "<": "number", "<=": "number", ">": "number", ">=": "number", "in": "list", "not in": "list",
}

var claimOps = map[string]bool{"contains": true, "not contains": true, "matches": true, "not matches": true}

var keyScopes = map[string]bool{"file": true, "project": true}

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
		message := fmt.Sprintf("decide: %s has version %s, and this decide reads version %d", FileName, shown, Version)
		if isInt && version == 1 {
			message += "; since version 1, keys became a table, sets, caps and floors became rules, and the four text and pattern fields became claims"
		}
		return Log{}, nil, text, Refusal{message}
	}
	var problems []string
	for _, key := range sortedKeys(raw) {
		if !topLevel[key] {
			problems = append(problems, "unknown top-level key "+key)
		}
	}
	log := Log{Keys: readKeys(raw, &problems)}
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
		if replacement, old := replaced[key]; old {
			report(key + " is replaced by " + replacement)
		} else if !fields[key] {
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
		ID:           id,
		Files:        list("files"),
		Except:       list("except"),
		Rules:        readRules(tables(table, "rules", report), report),
		Claims:       readClaims(tables(table, "claims", report), report),
		Supersedes:   text("supersedes"),
		SupersededBy: text("superseded_by"),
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

// Reads the [keys] table, reporting a missing table, an unknown scope, or values that are not a non-empty list.
func readKeys(raw map[string]any, problems *[]string) map[string]Key {
	value, present := raw["keys"]
	if !present {
		*problems = append(*problems, "missing top-level keys")
		return nil
	}
	table, ok := value.(map[string]any)
	if !ok {
		*problems = append(*problems, "top-level keys must be a [keys] table")
		return nil
	}
	keys := map[string]Key{}
	for _, name := range sortedKeys(table) {
		report := func(message string) {
			*problems = append(*problems, "keys "+name+": "+message)
		}
		entry, ok := table[name].(map[string]any)
		if !ok {
			report("must be a table of scope and values")
			continue
		}
		for _, field := range sortedKeys(entry) {
			if field != "scope" && field != "values" {
				report("unknown field " + field)
			}
		}
		key := Key{}
		key.Scope, _ = entry["scope"].(string)
		if !keyScopes[key.Scope] {
			report("scope must be file or project")
		}
		if values, present := entry["values"]; present {
			list, ok := values.([]any)
			if !ok || len(list) == 0 {
				report("values must be a non-empty list")
				list = nil
			}
			for _, item := range list {
				if KindOf(item) == "" || KindOf(item) != KindOf(list[0]) || !finite(item) {
					report("values must be finite text, numbers or bools of one type")
					list = nil
					break
				}
			}
			key.Values = list
		}
		keys[name] = key
	}
	return keys
}

// Returns the array of tables under key, reporting any other value.
func tables(table map[string]any, key string, report func(string)) []map[string]any {
	value, present := table[key]
	if !present {
		return nil
	}
	if list, ok := value.([]map[string]any); ok {
		return list
	}
	items, ok := value.([]any)
	if !ok {
		report(key + " must be an array of tables")
		return nil
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			report(key + " must be an array of tables")
			return nil
		}
		out = append(out, entry)
	}
	return out
}

func readRules(entries []map[string]any, report func(string)) []Rule {
	var rules []Rule
	for index, entry := range entries {
		name := fmt.Sprintf("rule %d", index+1)
		key, keyOK := entry["key"].(string)
		op, opOK := entry["op"].(string)
		value, valuePresent := entry["value"]
		if !keyOK || !opOK || !valuePresent || len(entry) != 3 {
			report(name + " needs key, op and value")
			continue
		}
		kind, known := ruleOps[op]
		if !known {
			report(name + " op " + op + " is not an operator")
			continue
		}
		if problem := ruleValueProblem(op, kind, value); problem != "" {
			report(name + " " + problem)
			continue
		}
		rules = append(rules, Rule{Key: key, Op: op, Value: value})
	}
	return rules
}

// Names what is wrong with a rule's value for its operator, or returns empty.
func ruleValueProblem(op, kind string, value any) string {
	switch kind {
	case "number":
		if KindOf(value) != "number" {
			return "op " + op + " needs a number"
		}
	case "single":
		if KindOf(value) == "" {
			return "op " + op + " needs text, a number or a bool"
		}
	case "list":
		items, ok := value.([]any)
		if !ok || len(items) == 0 {
			return "op " + op + " needs a non-empty list of one type"
		}
		first := KindOf(items[0])
		for _, item := range items {
			if kind := KindOf(item); kind == "" || kind != first {
				return "op " + op + " needs a non-empty list of one type"
			}
			if !finite(item) {
				return "value must be finite"
			}
		}
		return ""
	}
	if !finite(value) {
		return "value must be finite"
	}
	return ""
}

// Names a value's kind, text, number or bool, or returns empty for anything else.
func KindOf(value any) string {
	switch value.(type) {
	case string:
		return "text"
	case int64, float64:
		return "number"
	case bool:
		return "bool"
	}
	return ""
}

func finite(value any) bool {
	number, isFloat := value.(float64)
	return !isFloat || (!math.IsInf(number, 0) && !math.IsNaN(number))
}

func readClaims(entries []map[string]any, report func(string)) []Claim {
	var claims []Claim
	for index, entry := range entries {
		name := fmt.Sprintf("claim %d", index+1)
		op, opOK := entry["op"].(string)
		value, valuePresent := entry["value"]
		if !opOK || !valuePresent || len(entry) != 2 {
			report(name + " needs op and value")
			continue
		}
		if !claimOps[op] {
			report(name + " op " + op + " is not a claim operator")
			continue
		}
		text, ok := value.(string)
		if !ok {
			report(name + " value must be text")
			continue
		}
		if op == "matches" || op == "not matches" {
			if _, err := regexp.Compile("(?m)" + text); err != nil {
				report(fmt.Sprintf("%s pattern %q does not compile: %v", name, text, err))
				continue
			}
		}
		claims = append(claims, Claim{Op: op, Value: text})
	}
	return claims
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
