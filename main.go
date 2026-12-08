package main

import (
	"os"

	"github.com/whaaaley/decide/src/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], ".", os.Stdout))
}
