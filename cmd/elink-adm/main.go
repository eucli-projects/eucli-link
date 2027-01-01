package main

import (
	"os"

	"eucli-link/internal/cli"
)

func main() {
	os.Exit(cli.RunAdmin(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
