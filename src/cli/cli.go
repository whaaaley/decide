package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/whaaaley/decide/src/check"
	"github.com/whaaaley/decide/src/decisions"
	"github.com/whaaaley/decide/src/files"
)

const usage = "usage: decide check | decide decide <id> accept|reject --key <k>"

// Runs one decide command in dir, writing its output to stdout, and returns the exit code.
func Run(args []string, dir, stateHome string, stdin io.Reader, stdout io.Writer) int {
	if len(args) == 5 && args[0] == "decide" && args[3] == "--key" && (args[2] == "accept" || args[2] == "reject") {
		return runDecide(dir, stateHome, args[1:], stdin, stdout)
	}
	if len(args) != 1 || args[0] != "check" {
		return refusal(stdout, usage, "decide takes check, or decide with a request id, accept or reject, and --key", "run decide check")
	}
	log, problems, text, err := decisions.Load(dir)
	var refused decisions.Refusal
	if errors.As(err, &refused) {
		return refusal(stdout, refused.Message, "decide could not read the log", "fix what the line above names, then run decide check again")
	}
	if err != nil {
		return refusal(stdout, "decide: "+err.Error(), "decide could not read the log", "fix what the line above names, then run decide check again")
	}
	if len(problems) == 0 || !strings.HasPrefix(problems[0], decisions.FileName+": ") {
		current, err := currentValues(text)
		if err != nil {
			return refusal(stdout, "decide: "+err.Error(), "decide could not read the log", "fix what the line above names, then run decide check again")
		}
		var held pinError
		if err := sealed(dir, stateHome, current); errors.As(err, &held) {
			return refusal(stdout, held.message, "the log differs from what the user last accepted", held.next)
		} else if err != nil {
			return refusal(stdout, "decide: "+err.Error(), "decide could not open its state folder", "set XDG_STATE_HOME or HOME to a folder decide can write, then run decide check again")
		}
	}
	var noClaim []string
	checked := len(problems) == 0
	if checked {
		paths, err := files.List(dir, log.Ignore)
		if err != nil {
			return refusal(stdout, "decide: "+err.Error(), "decide could not list the project's files", "fix what the line above names, then run decide check again")
		}
		var warnings []string
		problems, warnings, noClaim = check.Run(log, paths, func(path string) (string, error) {
			data, err := os.ReadFile(filepath.Join(dir, path))
			return string(data), err
		})
		for _, warning := range warnings {
			fmt.Fprintln(stdout, warning)
		}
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

func refusal(stdout io.Writer, message, hint, next string) int {
	fmt.Fprintln(stdout, message)
	fmt.Fprintln(stdout, "hint: "+hint)
	fmt.Fprintln(stdout, "next: "+next)
	return 2
}
