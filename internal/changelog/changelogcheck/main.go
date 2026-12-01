// Command changelogcheck runs [changelog.Check] on the docs folder that its
// argument names. It prints each finding and fails when there is one.
package main

import (
	"fmt"
	"os"

	"github.com/ditrytus/acs/internal/changelog"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: changelogcheck DOCS")
		os.Exit(2)
	}
	broken, err := changelog.Check(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	for _, line := range broken {
		fmt.Println(line)
	}
	if len(broken) > 0 {
		os.Exit(1)
	}
}
