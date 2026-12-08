package cli

import (
	"strings"
	"testing"
)

const header = `version = 1
keys = ["code.layout", "code.lines"]
unclaimed = []
ignore = []
`

// Runs decide in a new folder holding the given files, after the user accepts the log as first written, returning its exit code and output.
func run(t *testing.T, files map[string]string, args ...string) (int, string) {
	t.Helper()
	at := project(t, files)
	if code, _ := at.run(t, "", "check"); code == 2 {
		for _, request := range at.requests(t) {
			at.run(t, "", "decide", request.id, "accept", "--key", request.key)
		}
	}
	return at.run(t, "", args...)
}

// Builds a log from the header and the given decision tables, beside the files they govern.
func logWith(decisions ...string) map[string]string {
	return map[string]string{
		"decisions.toml": header + strings.Join(decisions, "\n"),
		"src/a.go":       "package a\n",
		"src/b.go":       "package b\n",
		"README.md":      "# readme\n",
	}
}

// Writes one decision table with the given extra lines after its required fields.
func decision(id, files string, extra ...string) string {
	lines := []string{
		"[[decision]]",
		`id = "` + id + `"`,
		`title = "A decision"`,
		"files = " + files,
		`decided_by = "Dustin"`,
		"date = 2026-12-08",
	}
	lines = append(lines, extra...)
	return strings.Join(lines, "\n") + "\n"
}

// Checks the exit code, that each text appears, and that every run ends with a hint: line then a next: line and prints no don't: line.
func expect(t *testing.T, code int, out string, wantCode int, wantText ...string) {
	t.Helper()
	if code != wantCode {
		t.Fatalf("exit %d, want %d; output:\n%s", code, wantCode, out)
	}
	for _, text := range wantText {
		if !strings.Contains(out, text) {
			t.Fatalf("output lacks %q:\n%s", text, out)
		}
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) < 2 || !strings.HasPrefix(lines[len(lines)-2], "hint: ") || !strings.HasPrefix(lines[len(lines)-1], "next: ") {
		t.Fatalf("output does not end with hint: and next: lines:\n%s", out)
	}
	if strings.Contains(out, "don't:") {
		t.Fatalf("output holds a don't: line:\n%s", out)
	}
}

// Fails unless one line of the output holds every part.
func expectLine(t *testing.T, out string, parts ...string) {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		holdsAll := true
		for _, part := range parts {
			if !strings.Contains(line, part) {
				holdsAll = false
			}
		}
		if holdsAll {
			return
		}
	}
	t.Fatalf("no line holds all of %q:\n%s", parts, out)
}

func TestRefusals(t *testing.T) {
	t.Run("refuses an unknown command with the usage line", func(t *testing.T) {
		code, out := run(t, logWith(), "list")

		expect(t, code, out, 2, "usage: decide check | decide decide <id> accept|reject --key <k>")
	})

	t.Run("refuses no command with the usage line", func(t *testing.T) {
		code, out := run(t, logWith())

		expect(t, code, out, 2, "usage: decide check | decide decide <id> accept|reject --key <k>")
	})

	t.Run("refuses an extra argument with the usage line", func(t *testing.T) {
		code, out := run(t, logWith(), "check", "now")

		expect(t, code, out, 2, "usage: decide check | decide decide <id> accept|reject --key <k>")
	})

	t.Run("refuses a folder with no decisions.toml", func(t *testing.T) {
		code, out := run(t, map[string]string{"a.txt": ""}, "check")

		expect(t, code, out, 2, "decide: decisions.toml not found")
	})

	t.Run("refuses a log whose version is not 1", func(t *testing.T) {
		files := logWith()
		files["decisions.toml"] = strings.Replace(files["decisions.toml"], "version = 1", "version = 2", 1)

		code, out := run(t, files, "check")

		expect(t, code, out, 2, "decide: decisions.toml has version 2, and this decide reads version 1")
	})

	t.Run("refuses a log whose version is not an integer", func(t *testing.T) {
		files := logWith()
		files["decisions.toml"] = strings.Replace(files["decisions.toml"], "version = 1", `version = "1"`, 1)

		code, out := run(t, files, "check")

		expect(t, code, out, 2, "and this decide reads version 1")
	})

	t.Run("refuses a log with no version", func(t *testing.T) {
		files := logWith()
		files["decisions.toml"] = strings.Replace(files["decisions.toml"], "version = 1\n", "", 1)

		code, out := run(t, files, "check")

		expect(t, code, out, 2, "and this decide reads version 1")
	})
}

func TestCheckPasses(t *testing.T) {
	t.Run("passes a consistent log", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["src/**"]`, `requires_text = ["package"]`)), "check")

		expect(t, code, out, 0)
		expectLine(t, out, "0 active decisions have no claim:", "none")
	})
}

func TestCheckSchema(t *testing.T) {
	t.Run("reports a file that is not valid TOML", func(t *testing.T) {
		files := logWith()
		files["decisions.toml"] = header + "[[decision]\n"

		code, out := run(t, files, "check")

		expect(t, code, out, 1, "line")
	})

	t.Run("reports an unknown key in a decision with its id", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["src/**"]`, `requires_text = ["package"]`, `owner = "x"`)), "check")

		expect(t, code, out, 1, "D-0001", "owner")
	})

	t.Run("reports an unknown top-level key", func(t *testing.T) {
		files := logWith(decision("D-0001", `["src/**"]`, `requires_text = ["package"]`))
		files["decisions.toml"] = "colour = \"red\"\n" + files["decisions.toml"]

		code, out := run(t, files, "check")

		expect(t, code, out, 1, "colour")
	})

	t.Run("reports a value of the wrong type", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `"src/**"`, `requires_text = ["package"]`)), "check")

		expect(t, code, out, 1, "files")
	})

	t.Run("reports a missing required field with the decision's id", func(t *testing.T) {
		table := strings.Replace(decision("D-0001", `["src/**"]`, `requires_text = ["package"]`), "title = \"A decision\"\n", "", 1)

		code, out := run(t, logWith(table), "check")

		expect(t, code, out, 1, "D-0001", "title")
	})

	t.Run("reports a missing top-level list", func(t *testing.T) {
		files := logWith(decision("D-0001", `["src/**"]`, `requires_text = ["package"]`))
		files["decisions.toml"] = strings.Replace(files["decisions.toml"], "keys = [\"code.layout\", \"code.lines\"]\n", "", 1)

		code, out := run(t, files, "check")

		expect(t, code, out, 1, "keys")
	})

	t.Run("reports a top-level list that is not an array of strings", func(t *testing.T) {
		files := logWith(decision("D-0001", `["src/**"]`, `requires_text = ["package"]`))
		files["decisions.toml"] = strings.Replace(files["decisions.toml"], "ignore = []", "ignore = [1]", 1)

		code, out := run(t, files, "check")

		expect(t, code, out, 1, "ignore")
	})

	t.Run("reports an id that is not D- and four digits", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-12", `["src/**"]`, `requires_text = ["package"]`)), "check")

		expect(t, code, out, 1, "D-12")
	})

	t.Run("reports an empty id", func(t *testing.T) {
		code, out := run(t, logWith(decision("", `["src/**"]`, `requires_text = ["package"]`)), "check")

		expect(t, code, out, 1, `""`)
	})

	t.Run("reports an empty supersede link", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["src/**"]`, `supersedes = ""`, `requires_text = ["package"]`)), "check")

		expect(t, code, out, 1, "D-0001", "supersedes")
	})

	t.Run("reports a decision that supersedes itself", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["src/**"]`, `supersedes = "D-0001"`, `superseded_by = "D-0001"`)), "check")

		expect(t, code, out, 1, "D-0001", "itself")
	})

	t.Run("prints the unclaimed count as unknown while the log has schema problems", func(t *testing.T) {
		files := logWith(decision("D-0001", `["src/**"]`))
		files["decisions.toml"] = "colour = \"red\"\n" + files["decisions.toml"]

		code, out := run(t, files, "check")

		expect(t, code, out, 1, "unknown until the problems above are fixed")
	})

	t.Run("reports two decisions with the same id", func(t *testing.T) {
		one := decision("D-0001", `["src/**"]`, `requires_text = ["package"]`)

		code, out := run(t, logWith(one, one), "check")

		expect(t, code, out, 1, "D-0001")
	})

	t.Run("reports a pattern that does not compile", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["src/**"]`, `requires_pattern = ["("]`)), "check")

		expect(t, code, out, 1, "D-0001", "(")
	})
}

func TestCheckLists(t *testing.T) {
	t.Run("reports a setting key missing from keys", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["src/**"]`, `sets = { "code.colour" = "red" }`)), "check")

		expect(t, code, out, 1, "D-0001", "code.colour")
	})

	t.Run("reports an active decision with no claim that unclaimed does not list", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["src/**"]`)), "check")

		expect(t, code, out, 1, "D-0001")
	})

	t.Run("passes a decision with no claim that unclaimed lists, counting only active unclaimed ones", func(t *testing.T) {
		unclaimedOne := decision("D-0001", `["src/**"]`)
		claimed := decision("D-0002", `["src/**"]`, `supersedes = "D-0003"`, `requires_text = ["package"]`)
		superseded := decision("D-0003", `["src/**"]`, `superseded_by = "D-0002"`)
		files := logWith(unclaimedOne, claimed, superseded)
		files["decisions.toml"] = strings.Replace(files["decisions.toml"], "unclaimed = []", `unclaimed = ["D-0001"]`, 1)

		code, out := run(t, files, "check")

		expect(t, code, out, 0)
		expectLine(t, out, "1 active decisions have no claim:", "D-0001")
	})
}

func TestCheckGlobs(t *testing.T) {
	t.Run("reports a glob matching no file", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["docs/**"]`, `requires_text = ["x"]`)), "check")

		expect(t, code, out, 1, "D-0001", "docs/**")
	})

	t.Run("reports a glob matching only ignored files", func(t *testing.T) {
		files := logWith(decision("D-0001", `["src/**"]`, `requires_text = ["package"]`))
		files["decisions.toml"] = strings.Replace(files["decisions.toml"], "ignore = []", `ignore = ["src/**"]`, 1)

		code, out := run(t, files, "check")

		expect(t, code, out, 1, "D-0001", "src/**")
	})
}

func TestCheckSupersede(t *testing.T) {
	t.Run("passes a supersede link both decisions state", func(t *testing.T) {
		older := decision("D-0001", `["src/**"]`, `superseded_by = "D-0002"`, `sets = { "code.layout" = "one" }`)
		newer := decision("D-0002", `["src/**"]`, `supersedes = "D-0001"`, `sets = { "code.layout" = "split" }`)

		code, out := run(t, logWith(older, newer), "check")

		expect(t, code, out, 0)
	})

	t.Run("reports a supersedes link the named decision does not answer", func(t *testing.T) {
		older := decision("D-0001", `["src/**"]`, `requires_text = ["package"]`)
		newer := decision("D-0002", `["src/**"]`, `supersedes = "D-0001"`, `requires_text = ["package"]`)

		code, out := run(t, logWith(older, newer), "check")

		expect(t, code, out, 1, "D-0002", "D-0001")
	})

	t.Run("reports a superseded_by link naming no decision", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["src/**"]`, `superseded_by = "D-0099"`, `requires_text = ["package"]`)), "check")

		expect(t, code, out, 1, "D-0001", "D-0099")
	})
}

func TestCheckConflicts(t *testing.T) {
	cases := []struct {
		name     string
		claimA   string
		claimB   string
		conflict bool
	}{
		{"reports two sets of one key to different values", `sets = { "code.layout" = "one" }`, `sets = { "code.layout" = "split" }`, true},
		{"passes two sets of one key to the same value", `sets = { "code.layout" = "split" }`, `sets = { "code.layout" = "split" }`, false},
		{"reports a floor above a cap", `caps = { "code.lines" = 3 }`, `floors = { "code.lines" = 5 }`, true},
		{"passes a floor below a cap", `caps = { "code.lines" = 5 }`, `floors = { "code.lines" = 3 }`, false},
		{"reports a set above a cap", `sets = { "code.lines" = 7 }`, `caps = { "code.lines" = 3 }`, true},
		{"passes a set under a cap", `sets = { "code.lines" = 2 }`, `caps = { "code.lines" = 3 }`, false},
		{"reports a set below a floor", `sets = { "code.lines" = 2 }`, `floors = { "code.lines" = 3 }`, true},
		{"reports a text both required and forbidden", `requires_text = ["package"]`, `forbids_text = ["package"]`, true},
		{"reports a pattern both required and forbidden", `requires_pattern = ["^package"]`, `forbids_pattern = ["^package"]`, true},
		{"reports a fixed integer and a fixed string of the same digits", `sets = { "code.layout" = 1 }`, `sets = { "code.layout" = "1" }`, true},
		{"reports a floor one above a cap past float precision", `caps = { "code.lines" = 9007199254740992 }`, `floors = { "code.lines" = 9007199254740993 }`, true},
		{"reports an integer floor one above a float cap past float precision", `caps = { "code.lines" = 9007199254740992.0 }`, `floors = { "code.lines" = 9007199254740993 }`, true},
		{"passes a required and a forbidden text that differ", `requires_text = ["package"]`, `forbids_text = ["panic("]`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out := run(t, logWith(decision("D-0001", `["src/**"]`, c.claimA), decision("D-0002", `["src/*.go"]`, c.claimB)), "check")

			if !c.conflict {
				expect(t, code, out, 0)
				return
			}
			expect(t, code, out, 1)
			expectLine(t, out, "D-0001", "D-0002", "src/a.go", "src/b.go")
		})
	}

	t.Run("passes clashing claims on decisions sharing no file", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["src/**"]`, `sets = { "code.layout" = "one" }`), decision("D-0002", `["README.md"]`, `sets = { "code.layout" = "split" }`)), "check")

		expect(t, code, out, 0)
	})

	t.Run("passes clashing claims when one decision is superseded", func(t *testing.T) {
		older := decision("D-0001", `["src/**"]`, `superseded_by = "D-0002"`, `forbids_text = ["package"]`)
		newer := decision("D-0002", `["src/**"]`, `supersedes = "D-0001"`, `requires_text = ["package"]`)

		code, out := run(t, logWith(older, newer), "check")

		expect(t, code, out, 0)
	})
}

func TestCheckFailureGuidance(t *testing.T) {
	t.Run("ends a failed check with a next line telling to fix each problem", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["docs/**"]`, `requires_text = ["x"]`)), "check")

		expect(t, code, out, 1)
		expectLine(t, out, "next: ", "fix each problem")
	})
}
