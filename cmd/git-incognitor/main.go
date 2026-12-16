// Command git-incognitor is the former name of git-incognito, kept so existing
// hooks and scripts that call it keep working.
package main

import (
	"os"

	"github.com/glincker/git-incognito/internal/cli"
)

func main() { os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr)) }
