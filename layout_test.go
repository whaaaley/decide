package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/whaaaley/decide/src/testtree"
)

// One violation as konsistent's JSON output reports it.
type violation struct {
	ConventionName string `json:"conventionName"`
	Message        string `json:"message"`
}

// Runs the repository's pinned konsistent with konsistent.json in a fixture tree, returning the violations it reports.
func konsistent(t *testing.T, files map[string]string) []violation {
	t.Helper()
	repo, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	config, err := os.ReadFile(filepath.Join(repo, "konsistent.json"))
	if err != nil {
		t.Fatal(err)
	}
	files["konsistent.json"] = string(config)
	root := testtree.With(t, files)
	binary := filepath.Join(repo, "node_modules", ".bin", "konsistent")
	if _, err := os.Stat(binary); err != nil {
		t.Fatalf("konsistent is not installed; run pnpm install: %v", err)
	}
	command := exec.Command(binary, "check", "--format=json")
	command.Dir = root
	// A failing check still prints its report, so only unparsable output is an error here.
	out, _ := command.Output()
	var found []violation
	if err := json.Unmarshal(out, &found); err != nil {
		t.Fatalf("konsistent printed no JSON report: %v\n%s", err, out)
	}
	return found
}

// The root files and folders the root convention requires, beside go.mod.
func rootTree() map[string]string {
	files := map[string]string{"src/area/area.go": "", "src/area/area_test.go": "", "scripts/check": "", "chapters/a.toml": "", "sagas/a.toml": ""}
	for _, name := range []string{"go.mod", "main.go", "go.sum", "README.md", "SKILL.md", "LICENSE", "decisions.toml", "tools.config.json", "package.json"} {
		files[name] = ""
	}
	// A shim on the path parses package.json before konsistent runs, so it must hold valid JSON.
	files["package.json"] = "{}\n"
	files["tools.config.json"] = "{}\n"
	return files
}

// Fails unless konsistent reports a violation of the named convention.
func refuses(t *testing.T, files map[string]string, convention string) {
	t.Helper()
	found := konsistent(t, files)
	for _, each := range found {
		if each.ConventionName == convention {
			return
		}
	}
	t.Fatalf("konsistent reported no %s violation: %+v", convention, found)
}

func TestLayout(t *testing.T) {
	t.Run("passes a complete layout, the test helper package included with no test of its own", func(t *testing.T) {
		files := rootTree()
		files["src/testtree/testtree.go"] = ""

		found := konsistent(t, files)

		if len(found) != 0 {
			t.Fatalf("konsistent refused a complete layout: %+v", found)
		}
	})

	t.Run("refuses a root missing a required file", func(t *testing.T) {
		files := rootTree()
		delete(files, "go.sum")

		refuses(t, files, "root")
	})

	t.Run("refuses a root with no go.mod", func(t *testing.T) {
		files := rootTree()
		delete(files, "go.mod")

		refuses(t, files, "root")
	})

	t.Run("refuses a package with no source named for it", func(t *testing.T) {
		files := rootTree()
		files["src/other/wrong.go"] = ""
		files["src/other/wrong_test.go"] = ""

		refuses(t, files, "packages")
	})

	t.Run("refuses a source with no test beside it", func(t *testing.T) {
		files := rootTree()
		delete(files, "src/area/area_test.go")

		refuses(t, files, "sources-tested")
	})

	t.Run("refuses a folder nested under chapters", func(t *testing.T) {
		files := rootTree()
		files["chapters/nested/a.toml"] = ""

		refuses(t, files, "chapters")
	})

	t.Run("refuses a folder nested under sagas", func(t *testing.T) {
		files := rootTree()
		files["sagas/nested/a.toml"] = ""

		refuses(t, files, "sagas")
	})
}
