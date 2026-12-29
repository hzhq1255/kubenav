package main

import (
	"os"

	"github.com/hzhq1255/kubenav/internal/commands"
)

func main() {
	os.Exit(commands.Execute(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
