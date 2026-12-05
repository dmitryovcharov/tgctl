package main

import (
	"os"

	"tgctl/internal/cli"
	_ "tgctl/internal/tdpin"
)

func main() {
	os.Exit(cli.ExecuteExit(os.Args[1:]))
}
