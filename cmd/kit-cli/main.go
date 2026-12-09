package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
)

var errUsage = errors.New("invalid usage")

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()

	switch {
	case errors.Is(err, errUsage):
		os.Exit(2)
	case err != nil:
		fmt.Fprintln(os.Stderr, "kit-cli:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		toolsDesc := []string{
			"* init: project setup using the functionalities from kit",
			"* fetchjs: Node free JS dependency fetching versioned tool",
		}

		fmt.Fprintln(stderr, "kit-cli usage:")
		for _, d := range toolsDesc {
			fmt.Fprintf(stderr, "\t%s\n", d)
		}
		return errUsage
	}

	cmd, cmdArgs := args[0], args[1:]
	switch cmd {
	case "fetchjs":
		return runFetchJS(ctx, cmdArgs, stdout, stderr)
	default:
		return errUsage
	}
}
