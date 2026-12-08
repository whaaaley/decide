package main

import (
	"os"
	"path/filepath"

	"github.com/whaaaley/decide/src/cli"
)

func main() {
	// The state folder is named for the project's absolute path, so decide is handed the working directory, never ".".
	dir, err := os.Getwd()
	if err != nil {
		os.Stdout.WriteString("decide: " + err.Error() + "\n")
		os.Exit(2)
	}
	os.Exit(cli.Run(os.Args[1:], dir, stateHome(), os.Stdin, os.Stdout))
}

// The folder decide keeps its state under: XDG_STATE_HOME, else HOME's .local/state, else none.
func stateHome() string {
	if home := os.Getenv("XDG_STATE_HOME"); home != "" {
		return home
	}
	if home := os.Getenv("HOME"); home != "" {
		return filepath.Join(home, ".local", "state")
	}
	return ""
}
