package decisions

import (
	"errors"
	"testing"

	"github.com/whaaaley/decide/src/testtree"
)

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
		text := "version = 1\nkeys = []\nunclaimed = []\nignore = []\n[[decision]]\nid = \"D-0001\"\ntitle = \"t\"\nfiles = [\"a\"]\ndecided_by = \"x\"\ndate = 2026-12-08\nforbids_text = [\"y\"]\n"
		root := testtree.With(t, map[string]string{FileName: text})

		log, problems, read, err := Load(root)

		if err != nil || len(problems) != 0 {
			t.Fatalf("err %v, problems %v", err, problems)
		}
		if string(read) != text || len(log.Decisions) != 1 || log.Decisions[0].ForbidsText[0] != "y" {
			t.Fatalf("log %+v read %q", log, read)
		}
	})
}
