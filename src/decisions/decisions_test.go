package decisions

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/whaaaley/decide/src/testtree"
)

const header = "version = 2\nunclaimed = []\nignore = []\n[keys]\n\"db.engine\" = { scope = \"project\", values = [\"sqlite\", \"postgres\"] }\n\"test.coverage\" = { scope = \"file\" }\n"

const decision = "[[decision]]\nid = \"D-0001\"\ntitle = \"t\"\nfiles = [\"a\"]\ndecided_by = \"x\"\ndate = 2026-12-08\n"

func load(t *testing.T, text string) ([]string, error) {
	t.Helper()
	root := testtree.With(t, map[string]string{FileName: text})
	_, problems, _, err := Load(root)
	return problems, err
}

func TestLoad(t *testing.T) {
	t.Run("refuses a folder with no log", func(t *testing.T) {
		root := testtree.With(t, map[string]string{"a.txt": ""})

		_, _, _, err := Load(root)

		var refusal Refusal
		if !errors.As(err, &refusal) {
			t.Fatalf("err = %v, want a Refusal", err)
		}
	})

	t.Run("reads a decision's fields and returns the bytes it read", func(t *testing.T) {
		text := header + "[[decision]]\nid = \"D-0001\"\ntitle = \"t\"\nfiles = [\"a\"]\nexcept = [\"b\"]\ndecided_by = \"x\"\ndate = 2026-12-08\nclaims = [{ op = \"not contains\", value = \"y\" }]\nrules = [{ key = \"db.engine\", op = \"in\", value = [\"sqlite\", \"postgres\"] }, { key = \"test.coverage\", op = \">=\", value = 80 }]\n"
		root := testtree.With(t, map[string]string{FileName: text})

		log, problems, read, err := Load(root)

		if err != nil || len(problems) != 0 {
			t.Fatalf("err %v, problems %v", err, problems)
		}
		if string(read) != text || len(log.Decisions) != 1 || log.Decisions[0].Claims[0] != (Claim{Op: "not contains", Value: "y"}) || log.Decisions[0].Except[0] != "b" || len(log.Decisions[0].Rules) != 2 || log.Decisions[0].Rules[1] != (Rule{Key: "test.coverage", Op: ">=", Value: int64(80)}) || log.Keys["db.engine"].Scope != "project" || len(log.Keys["db.engine"].Values) != 2 {
			t.Fatalf("log %+v read %q", log, read)
		}
	})

	t.Run("refuses a version 1 log naming what changed", func(t *testing.T) {
		_, err := load(t, "version = 1\nkeys = []\nunclaimed = []\nignore = []\n")

		var refusal Refusal
		if !errors.As(err, &refusal) || !strings.Contains(refusal.Message, "this decide reads version 2") || !strings.Contains(refusal.Message, "keys became a table") || !strings.Contains(refusal.Message, "claims") {
			t.Fatalf("err = %v, want a version 2 refusal naming the changes", err)
		}
	})

	t.Run("reports each old claim field naming its replacement", func(t *testing.T) {
		problems, err := load(t, header+decision+"sets = { \"test.coverage\" = 1 }\nrequires_text = [\"x\"]\n")

		want := []string{"D-0001: requires_text is replaced by claims", "D-0001: sets is replaced by rules"}
		if err != nil || !slices.Equal(problems, want) {
			t.Fatalf("problems %v err %v, want %v", problems, err, want)
		}
	})

	t.Run("reports a keys entry with an unknown scope", func(t *testing.T) {
		problems, err := load(t, "version = 2\nunclaimed = []\nignore = []\n[keys]\n\"k\" = { scope = \"folder\" }\n")

		if want := []string{"keys k: scope must be file or project"}; err != nil || !slices.Equal(problems, want) {
			t.Fatalf("problems %v err %v, want %v", problems, err, want)
		}
	})

	t.Run("reports key values that are not finite", func(t *testing.T) {
		problems, err := load(t, "version = 2\nunclaimed = []\nignore = []\n[keys]\n\"k\" = { scope = \"file\", values = [nan] }\n")

		if want := []string{"keys k: values must be finite text, numbers or bools of one type"}; err != nil || !slices.Equal(problems, want) {
			t.Fatalf("problems %v err %v, want %v", problems, err, want)
		}
	})

	rules := []struct {
		name, rule, problem string
	}{
		{"reports an unknown operator", `{ key = "test.coverage", op = "=>", value = 80 }`, "D-0001: rule 1 op => is not an operator"},
		{"reports a text value for a number operator", `{ key = "test.coverage", op = ">=", value = "80" }`, "D-0001: rule 1 op >= needs a number"},
		{"reports an empty in list", `{ key = "test.coverage", op = "in", value = [] }`, "D-0001: rule 1 op in needs a non-empty list of one type"},
		{"reports an in list of mixed types", `{ key = "test.coverage", op = "in", value = [1, "a"] }`, "D-0001: rule 1 op in needs a non-empty list of one type"},
		{"reports an infinite number", `{ key = "test.coverage", op = "<=", value = inf }`, "D-0001: rule 1 value must be finite"},
		{"reports a list for =", `{ key = "test.coverage", op = "=", value = [1] }`, "D-0001: rule 1 op = needs text, a number or a bool"},
		{"reports a rule missing its key", `{ op = "=", value = 1 }`, "D-0001: rule 1 needs key, op and value"},
	}
	for _, c := range rules {
		t.Run(c.name, func(t *testing.T) {
			problems, err := load(t, header+decision+"rules = ["+c.rule+"]\n")

			if want := []string{c.problem}; err != nil || !slices.Equal(problems, want) {
				t.Fatalf("problems %v err %v, want %v", problems, err, want)
			}
		})
	}

	claims := []struct {
		name, claim, problem string
	}{
		{"reports an unknown claim operator", `{ op = "has", value = "x" }`, "D-0001: claim 1 op has is not a claim operator"},
		{"reports a claim whose value is not text", `{ op = "contains", value = 1 }`, "D-0001: claim 1 value must be text"},
		{"reports a pattern that does not compile", `{ op = "matches", value = "(" }`, "D-0001: claim 1 pattern \"(\" does not compile"},
	}
	for _, c := range claims {
		t.Run(c.name, func(t *testing.T) {
			problems, err := load(t, header+decision+"claims = ["+c.claim+"]\n")

			if len(problems) != 1 || err != nil || !strings.HasPrefix(problems[0], c.problem) {
				t.Fatalf("problems %v err %v, want one starting %q", problems, err, c.problem)
			}
		})
	}
}
