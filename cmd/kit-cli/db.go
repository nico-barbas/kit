package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	// "go/parser"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
)

type kitDBTranspiler struct {
	fset *token.FileSet
	pkgs map[string]kitDBPackage
}

type kitDBPackage struct {
	Name       string
	Dir        string
	ImportPath string
	GoFiles    []string
	Imports    []string
	Export     string
}

func runKitDB(_ context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: schema [path-to-go-schema-package]")
		return errUsage
	}
	schemaPath := args[0]

	schemaStat, err := os.Stat(schemaPath)
	if err != nil {
		return fmt.Errorf("open schema package %s: %w", schemaPath, err)
	}

	if !schemaStat.IsDir() {
		return fmt.Errorf("schema path %s is not a directory", schemaPath)
	}

	schemaPath, err = filepath.Abs(schemaPath)
	if err != nil {
		return fmt.Errorf("schema package absolute path %s: %w", schemaPath, err)
	}

	if err := validateKitDBPackage(schemaPath, stderr); err != nil {
		return err
	}

	var errBuf bytes.Buffer

	cmd := exec.Command("go", "list", "-json", "-deps", "-export", schemaPath)
	// cmd.Stdout = stdout
	cmd.Stderr = io.MultiWriter(stderr, &errBuf)

	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("go list schema %s: %w", schemaPath, err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("go list process %s: %w", schemaPath, err)
	}

	transpiler := kitDBTranspiler{
		fset: token.NewFileSet(),
		pkgs: map[string]kitDBPackage{},
	}

	dec := json.NewDecoder(pipe)
	for dec.More() {
		var pkg kitDBPackage
		if err := dec.Decode(&pkg); err != nil {
			cmd.Process.Kill()
			cmd.Wait()
			// A bit shit
			return fmt.Errorf("go package parse %s: %w", schemaPath, err)
		}

		transpiler.pkgs[pkg.ImportPath] = pkg
	}

	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("go list failure for %s: %w\n%s", schemaPath, err, errBuf.Bytes())
	}

	// TODO(nico): collect errors instead of returning
	for _, pkg := range transpiler.pkgs {
		astFiles := make([]*ast.File, len(pkg.GoFiles))
		for i, file := range pkg.GoFiles {
			filePath := strings.Join([]string{pkg.Dir, file}, "/")
			astFile, err := parser.ParseFile(transpiler.fset, filePath, nil, parser.ParseComments)
			if err != nil {
				return fmt.Errorf("parse file %s: %w", file, err)
			}

			astFiles[i] = astFile
		}

		cfg := types.Config{
			Importer: importer.ForCompiler(transpiler.fset, "gc", transpiler.lookup),
		}

		checkedPkg, err := cfg.Check(pkg.ImportPath, transpiler.fset, astFiles, nil)
		if err != nil {
			return fmt.Errorf("check package %s: %w", pkg.Name, err)
		}

		fmt.Fprintf(stdout, "%#v\n", checkedPkg)
	}

	// file, err := parser.ParseFile(transpiler.fset, schemaPath, nil, parser.AllErrors|parser.ParseComments)
	// if err != nil {
	// 	return fmt.Errorf("parse schema file %s: %w", schemaPath, err)
	// }

	// fmt.Fprintf(stdout, "%#v\n", file)
	return nil
}

func validateKitDBPackage(rootPath string, stderr io.Writer) error {
	cmd := exec.Command("go", "list", "-find", "-json=Name,ImportPath,Dir,Module,Error", rootPath)
	cmd.Stderr = stderr

	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("go list validation %s: %w", rootPath, err)
	}

	var pkg kitDBPackage
	if err := json.Unmarshal(out, &pkg); err != nil {
		return fmt.Errorf("go package parse %s: %w", rootPath, err)
	}

	if pkg.Name == "main" {
		return fmt.Errorf(
			"go package %s is main package: move the schema to its own package", rootPath,
		)
	}

	return nil
}

func (t *kitDBTranspiler) lookup(path string) (io.ReadCloser, error) {
	pkg, exist := t.pkgs[path]
	if !exist {
		return nil, fmt.Errorf("import path %s path doesn't exist", path)
	}

	file, err := os.Open(pkg.Export)
	if err != nil {
		return nil, fmt.Errorf("package lookup %s: %w", path, err)
	}

	return file, nil
}
