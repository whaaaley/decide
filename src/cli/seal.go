package cli

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/whaaaley/decide/src/decisions"
	"github.com/whaaaley/decide/src/trust"
)

// The entry an unpinned log's one request names: every entry at once.
const logEntry = "the log"

const maxCode = 128

// One or more hex digits, the only code a front end may pass on standard input.
var codePattern = regexp.MustCompile(`^[0-9a-fA-F]+$`)

var lists = []string{"keys", "unclaimed", "ignore"}

// A refusal from the seal, with the next step it calls for.
type pinError struct {
	message string
	next    string
}

func (err pinError) Error() string {
	return err.message
}

type change struct {
	entry   string
	kind    string
	message string
	value   string
	detail  string
}

// Encodes a value as TOML with sorted keys, which keeps each value's type and every integer exact.
func encode(value any) (string, error) {
	var out bytes.Buffer
	if err := toml.NewEncoder(&out).Encode(map[string]any{"value": value}); err != nil {
		return "", err
	}
	return out.String(), nil
}

// The log's pinnable entries and their encoded values, from the same bytes check reads: each list, and each decision by id.
func currentValues(text []byte) (map[string]string, error) {
	raw := map[string]any{}
	if _, err := toml.Decode(string(text), &raw); err != nil {
		return nil, err
	}
	values := map[string]any{}
	for _, list := range lists {
		if value, present := raw[list]; present {
			values[list] = value
		}
	}
	tables, _ := raw["decision"].([]map[string]any)
	byID := map[string][]map[string]any{}
	for _, table := range tables {
		id, _ := table["id"].(string)
		byID[id] = append(byID[id], table)
	}
	for id, group := range byID {
		if len(group) == 1 {
			values["decision "+id] = group[0]
			continue
		}
		values["decision "+id] = group
	}
	current := map[string]string{}
	for entry, value := range values {
		encoded, err := encode(value)
		if err != nil {
			return nil, err
		}
		current[entry] = encoded
	}
	return current, nil
}

// Orders entries as keys, unclaimed and ignore, then decisions by id.
func order(entry string) string {
	if index := slices.Index(lists, entry); index >= 0 {
		return fmt.Sprintf("0%d", index)
	}
	return "1" + entry
}

func byOrder(a, b string) int {
	return strings.Compare(order(a), order(b))
}

// The value a request about an entry binds: the whole log for the unpinned request, else the entry's own value.
func valueOf(entry string, current map[string]string) string {
	if entry != logEntry {
		return current[entry]
	}
	var lines []string
	for _, name := range slices.SortedFunc(maps.Keys(current), byOrder) {
		lines = append(lines, name, current[name])
	}
	return strings.Join(lines, "\x00")
}

func changesOf(root string, state trust.State, current map[string]string) []change {
	if state.Unpinned {
		lines := []string{"accepting pins the log as it stands:"}
		for _, entry := range slices.SortedFunc(maps.Keys(current), byOrder) {
			lines = append(lines, entry+":", current[entry])
		}
		return []change{{entry: logEntry, kind: "unpinned", message: "decide state for " + root + " is not pinned yet", value: valueOf(logEntry, current), detail: strings.Join(lines, "\n")}}
	}

	entries := slices.Collect(maps.Keys(state.Pins))
	for entry := range current {
		if _, pinned := state.Pins[entry]; !pinned {
			entries = append(entries, entry)
		}
	}
	slices.SortFunc(entries, byOrder)

	var found []change
	for _, entry := range entries {
		pinned, wasPinned := state.Pins[entry]
		value, isCurrent := current[entry]
		if wasPinned && isCurrent && pinned == value {
			continue
		}
		next := change{entry: entry, value: value, detail: "pinned:\n" + pinned + "\ncurrent:\n" + value}
		_, isDecision := strings.CutPrefix(entry, "decision ")
		switch {
		case !isDecision:
			next.kind = "list-changed"
			next.message = "decisions.toml: " + entry + " changed outside decide"
		case !wasPinned:
			next.kind = "decision-added"
			next.message = "decisions.toml: " + entry + " is new and waits on the user"
		case !isCurrent:
			next.kind = "decision-removed"
			next.message = "decisions.toml: " + entry + " removed outside decide"
		default:
			next.kind = "decision-changed"
			next.message = "decisions.toml: " + entry + " changed outside decide"
		}
		found = append(found, next)
	}
	return found
}

// Pins an entry's current value, or drops its pin when the entry is gone, forgetting its rejection.
func pinCurrent(store *trust.Store, entry string, current map[string]string) {
	delete(store.State.Rejected, entry)
	if value, isCurrent := current[entry]; isCurrent {
		store.State.Pins[entry] = value
		return
	}
	delete(store.State.Pins, entry)
}

// Acts on one decision: an accept pins the entry's current value while its binding still matches, a reject records its binding.
func apply(store *trust.Store, decision trust.Decision, current map[string]string) {
	if !decision.Accepted {
		if !slices.Contains(store.State.Rejected[decision.Entry], decision.Binding) {
			store.State.Rejected[decision.Entry] = append(store.State.Rejected[decision.Entry], decision.Binding)
		}
		return
	}
	if trust.Binding(decision.Kind, decision.Entry, valueOf(decision.Entry, current)) != decision.Binding {
		return
	}
	if decision.Entry == logEntry {
		store.State.Pins = maps.Clone(current)
		clear(store.State.Rejected)
		store.State.Unpinned = false
		return
	}
	pinCurrent(store, decision.Entry, current)
}

// Finishes decisions cut off after their record, repairs requests, and refuses any entry changed by hand, raising a request for it.
func checkPins(root string, store *trust.Store, current map[string]string) error {
	unfinished, err := store.Unfinished()
	if err != nil {
		return err
	}
	for _, decision := range unfinished {
		apply(store, decision, current)
		store.State.Done[decision.ID] = true
		if err := store.Withdraw(decision.ID); err != nil {
			return err
		}
	}
	if store.Unpinned {
		store.State.Unpinned = true
	}
	if err := store.Repair(); err != nil {
		return err
	}

	changes := changesOf(root, store.State, current)
	bindings := map[string]string{}
	for _, next := range changes {
		bindings[next.entry] = trust.Binding(next.kind, next.entry, next.value)
	}
	raised := map[string]string{}
	for id, request := range store.State.Requests {
		if bindings[request.Entry] != request.Binding {
			if err := store.Withdraw(id); err != nil {
				return err
			}
			continue
		}
		raised[request.Entry] = id
	}
	for _, next := range changes {
		binding := bindings[next.entry]
		if _, held := raised[next.entry]; held || slices.Contains(store.State.Rejected[next.entry], binding) {
			continue
		}
		id, err := store.Publish(next.entry, next.kind, next.message, next.detail, binding)
		if err != nil {
			return err
		}
		raised[next.entry] = id
	}
	if err := store.Save(); err != nil {
		return err
	}

	if len(changes) == 0 {
		return nil
	}
	first := changes[0]
	if id, held := raised[first.entry]; held {
		return pinError{message: first.message, next: "wait for the user's decision on request " + id}
	}
	return pinError{message: first.message, next: "put " + first.entry + " back as pinned"}
}

// Opens the seal and refuses a log that differs from its pins.
func sealed(root, stateHome string, current map[string]string) error {
	store, err := trust.Open(root, stateHome)
	if err != nil {
		return err
	}
	defer store.Close()
	return checkPins(root, store, current)
}

// Settles a request, run by the user or a front end: decide decide <id> accept|reject --key <k>.
func runDecide(root, stateHome string, args []string, stdin io.Reader, stdout io.Writer) int {
	id, accepted, key := args[0], args[1] == "accept", args[3]
	refuse := func(message string) int {
		return refusal(stdout, message, "the request is still open", "settle it again with the request's own key, or run decide check to see what it waits on")
	}

	store, err := trust.Open(root, stateHome)
	if err != nil {
		return refuse("decide: " + err.Error())
	}
	defer store.Close()

	if !store.KeyMatches(id, key) {
		return refuse(fmt.Sprintf("that key is not request %s's", id))
	}
	text, err := os.ReadFile(filepath.Join(root, decisions.FileName))
	if err != nil {
		return refuse("decide: " + err.Error())
	}
	current, err := currentValues(text)
	if err != nil {
		return refuse("decide: " + err.Error())
	}
	request := store.State.Requests[id]
	if trust.Binding(request.Kind, request.Entry, valueOf(request.Entry, current)) != request.Binding {
		return refuse(fmt.Sprintf("request %s is stale: a newer request replaces it", id))
	}

	line, _ := bufio.NewReader(io.LimitReader(stdin, maxCode+2)).ReadString('\n')
	window := strings.TrimSuffix(line, "\n")
	if len(window) > maxCode || window != "" && !codePattern.MatchString(window) {
		return refuse("the code on standard input must be hex digits, at most 128")
	}
	decision := trust.Decision{ID: id, Entry: request.Entry, Kind: request.Kind, Binding: request.Binding, Accepted: accepted, Window: window}
	if err := store.Record(decision); err != nil {
		return refuse("decide: " + err.Error())
	}
	apply(store, decision, current)
	store.State.Done[id] = true
	if err := store.Withdraw(id); err != nil {
		return refuse("decide: " + err.Error())
	}
	if err := store.Save(); err != nil {
		return refuse("decide: " + err.Error())
	}

	verb := "rejected"
	if accepted {
		verb = "accepted"
	}
	fmt.Fprintf(stdout, "%s %s\n", verb, request.Entry)
	fmt.Fprintln(stdout, "hint: the request is settled, and others may still wait")
	fmt.Fprintln(stdout, "next: run decide check")
	return 0
}
