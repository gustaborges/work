// Command starter is the github-issues@builtin starter component.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/gustaborges/work/seed/githubissues"
)

func main() {
	if err := githubissues.Start(context.Background(), githubissues.GH, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "github-issues:", err)
		os.Exit(1)
	}
}
