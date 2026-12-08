package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/whaaaley/decide/src/check"
	"github.com/whaaaley/decide/src/decisions"
	"github.com/whaaaley/decide/src/files"
)

const usage = "usage: decide check"

// Runs one decide command in dir, writing its output to stdout, and returns the exit code.
func Run(args []string, dir string, stdout io.Writer) int {
	if len(args) != 1 || args[0] != "check" {
		return refuse(stdout, usage, "decide takes exactly one command", "run decide check")
	}
	log, problems, err := decisions.Load(dir)
	var refusal decisions.Refusal
	if errors.As(err, &refusal) {
		return refuse(stdout, refusal.Message, "decide could not read the log", "fix what the line above names, then run decide check again")
	}
	if err != nil {
		return refuse(stdout, "decide: "+err.Error(), "decide could not read the log", "fix what the line above names, then run decide check again")
	}
	var noClaim []string
	checked := len(problems) == 0
	if checked {
		paths, err := files.List(dir, log.Ignore)
		if err != nil {
			return refuse(stdout, "decide: "+err.Error(), "decide could not list the project's files", "fix what the line above names, then run decide check again")
		}
		problems, noClaim = check.Run(log, paths)
	}
	for _, problem := range problems {
		fmt.Fprintln(stdout, problem)
	}
	if len(problems) > 0 && noClaim == nil && !checked {
		fmt.Fprintln(stdout, "active decisions with no claim: unknown until the problems above are fixed")
	} else {
		listed := "none"
		if len(noClaim) > 0 {
			listed = strings.Join(noClaim, ", ")
		}
		fmt.Fprintf(stdout, "%d active decisions have no claim: %s\n", len(noClaim), listed)
	}
	if len(problems) > 0 {
		fmt.Fprintf(stdout, "hint: the log has %d problems\n", len(problems))
		fmt.Fprintln(stdout, "next: fix each problem printed above, then run decide check again")
		return 1
	}
	fmt.Fprintln(stdout, "hint: the log is consistent")
	fmt.Fprintln(stdout, "next: log each new decision in decisions.toml, then run decide check again")
	return 0
}

func refuse(stdout io.Writer, message, hint, next string) int {
	fmt.Fprintln(stdout, message)
	fmt.Fprintln(stdout, "hint: "+hint)
	fmt.Fprintln(stdout, "next: "+next)
	return 2
}
