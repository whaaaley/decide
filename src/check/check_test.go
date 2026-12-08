package check

import (
	"slices"
	"testing"

	"github.com/whaaaley/decide/src/decisions"
)

func TestRun(t *testing.T) {
	t.Run("reports a conflict only on files both decisions govern", func(t *testing.T) {
		log := decisions.Log{Decisions: []decisions.Decision{
			{ID: "D-0001", Files: []string{"src/**"}, RequiresText: []string{"x"}},
			{ID: "D-0002", Files: []string{"src/a.go"}, ForbidsText: []string{"x"}},
		}}

		problems, _ := Run(log, []string{"src/a.go", "src/b.go"})

		if want := []string{"Conflict: D-0001 and D-0002 cannot both hold on src/a.go"}; !slices.Equal(problems, want) {
			t.Fatalf("problems = %v, want %v", problems, want)
		}
	})

	t.Run("lists an active decision with no claim", func(t *testing.T) {
		log := decisions.Log{Unclaimed: []string{"D-0001"}, Decisions: []decisions.Decision{{ID: "D-0001", Files: []string{"src/**"}}}}

		problems, noClaim := Run(log, []string{"src/a.go"})

		if len(problems) != 0 || !slices.Equal(noClaim, []string{"D-0001"}) {
			t.Fatalf("problems %v and no claim %v, want none and D-0001", problems, noClaim)
		}
	})
}
