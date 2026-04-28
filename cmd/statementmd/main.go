// statementmd is a CLI for inspecting how the library converts a file.
//
// Usage:
//
//	statementmd path/to/statement.pdf
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/sagarjhaa/statementmd"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: statementmd <file>")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	out, err := statementmd.ConvertContext(ctx, os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Print(out)
}
