// Command provider is the github-issues@builtin provider component.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/gustaborges/work/seed/githubissues"
)

func main() {
	if err := githubissues.ServeProvider(context.Background(), githubissues.GH, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "github-issues:", err)
		os.Exit(1)
	}
}
