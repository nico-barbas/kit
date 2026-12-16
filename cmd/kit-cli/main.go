package main

/*
This is a cli tool to manage projects built with kit.

It currently use a JSON config file to keep everything in one place and not have to
bother about remember what to pass to the sub tool. I will probably move to a TOML file
or something but for now this is fine and we don't rely on third-party
*/

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
)

var errUsage = errors.New("invalid usage")

var defaultConfPath = ".kit.conf.json"

type config struct {
	SchemaDir       string `json:"schemaDir"`
	FetchJSLockfile string `json:"fetchJSLockfile"`
}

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
			"* new: Project setup using the functionalities from kit",
			"* add: Add plugins into a project",
			"* schema: Schema migration tool from go files",
			"* fetchjs: Node free JS dependency fetching versioned tool",
		}

		fmt.Fprintln(stderr, "kit-cli usage: [tool] ?[kit-conf-file]")
		for _, d := range toolsDesc {
			fmt.Fprintf(stderr, "\t%s\n", d)
		}
		return errUsage
	}

	cmd := args[0]
	switch cmd {
	case "new":
		return runKitNew(ctx, args[1:], stdout, stderr)
	case "schema":
		confPath := defaultConfPath
		if len(args) == 2 {
			confPath = args[1]
		}

		cfg, err := loadConfig(confPath)
		if err != nil {
			return err
		}

		return runKitDB(ctx, []string{cfg.SchemaDir}, stdout, stderr)
	case "add":
		return fmt.Errorf("add not implemented yet")
	case "fetchjs":
		confPath := defaultConfPath
		if len(args) == 2 {
			confPath = args[1]
		}

		cfg, err := loadConfig(confPath)
		if err != nil {
			return err
		}

		return runFetchJS(ctx, []string{cfg.FetchJSLockfile}, stdout, stderr)
	default:
		return errUsage
	}
}

func loadConfig(path string) (*config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config file %s: %w", path, err)
	}

	cfg := &config{}
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config file %s: %w", path, err)
	}

	if len(cfg.SchemaDir) == 0 {
		return nil, fmt.Errorf("schemaDir must be set")
	}

	if len(cfg.FetchJSLockfile) == 0 {
		return nil, fmt.Errorf("fetchJSLockfile must be set")
	}

	return cfg, nil
}
