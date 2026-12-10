package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/nico-barbas/kit/examples"
)

var (
	kitNewGoMod = `module {mod}

go 1.26.8

require (
	github.com/nico-barbas/kit {kitVersion}
)

tool github.com/nico-barbas/kit/cmd/kit-cli

`
	kitNewGoModLocal = `module {mod}

go 1.26.8

tool github.com/nico-barbas/kit/cmd/kit-cli

`
	kitNewStarterModPrefix = "\"github.com/nico-barbas/kit/examples/starter"
)

func runKitNew(_ context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) < 2 {
		fmt.Fprintln(stderr, "usage: new [path-to-project-dir] [project-module-name]")
		return errUsage
	}

	projectModName := args[1]
	projectPath, err := filepath.Abs(args[0])
	if err != nil {
		return fmt.Errorf("project abs path %s: %w", args[0], err)
	}

	if empty, err := isKitNewDirEmpty(projectPath); !empty || err != nil {
		// Shit diag, it's fine for now
		return fmt.Errorf("project dir %s: not empty or %w", projectPath, err)
	}

	projectGoMod, localKit, err := buildKitNewGoMod(projectModName)
	if err != nil {
		return err
	}

	dir, err := fs.Sub(examples.StarterTemplate, "starter")
	if err != nil {
		return fmt.Errorf("project template: %w", err)
	}

	if err := os.CopyFS(projectPath, dir); err != nil {
		return fmt.Errorf("project %s failed to init: %w", projectModName, err)
	}

	projectGoModPath := filepath.Join(projectPath, "go.mod")
	if err := os.WriteFile(projectGoModPath, []byte(projectGoMod), 0o644); err != nil {
		os.RemoveAll(projectPath)
		return fmt.Errorf("project %s failed to create go.mod: %w", projectModName, err)
	}

	if err := rewritKitNewProjectImports(projectPath, projectModName); err != nil {
		os.RemoveAll(projectPath)
		return err
	}

	buildString := "remote kit build "
	nextInstructions := fmt.Sprintf(`run "cd %s && go mod tidy && go tool kit-cli fetchjs" to get started`, args[0])
	if localKit {
		buildString = "local kit build"
		nextInstructions = fmt.Sprintf(
			`add %s to your go.work then run "cd %s && go tool kit-cli fetchjs" to get started`, args[0], args[0],
		)
	}

	fmt.Fprintf(stdout, `---
%s
%s successfully created!
%s
---
`, buildString, projectModName, nextInstructions)

	return nil
}

func buildKitNewGoMod(modName string) (out string, local bool, err error) {
	if len(modName) == 0 || modName == "." || modName == ".." {
		return "", false, fmt.Errorf("new mod %s: invalid name", modName)
	}

	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "", false, fmt.Errorf("kit build info %s: failed", modName)
	}

	isLocal := false
	for _, s := range info.Settings {
		if s.Key == "vcs" {
			isLocal = true
			break
		}
	}
	isLocal = isLocal || (info.Main.Version == "(devel)" || info.Main.Version == "")

	if isLocal {
		return strings.Replace(kitNewGoModLocal, "{mod}", modName, 1), true, nil
	} else {
		out := strings.Replace(
			strings.Replace(kitNewGoMod, "{mod}", modName, 1),
			"{kitVersion}",
			info.Main.Version,
			1,
		)

		return out, false, nil
	}
}

func isKitNewDirEmpty(path string) (bool, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}

	if err != nil {
		return false, err
	}
	defer f.Close()

	_, err = f.Readdirnames(1)
	if errors.Is(err, io.EOF) {
		return true, nil
	}
	return false, err
}

func rewritKitNewProjectImports(projectPath string, projectModName string) error {
	replace := strings.Join([]string{"\"", projectModName}, "")

	err := filepath.WalkDir(projectPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			return nil
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		newData := strings.ReplaceAll(string(data), kitNewStarterModPrefix, replace)
		if newData != string(data) {
			err := os.WriteFile(path, []byte(newData), 0o644)
			if err != nil {
				return err
			}
		}

		return nil
	})

	if err != nil {
		return fmt.Errorf("project %s failed to rewrite imports: %w", projectModName, err)
	}

	return nil
}
