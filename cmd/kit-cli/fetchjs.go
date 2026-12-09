package main

import (
	"context"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type fetchJSLib struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	URL       string `json:"url"`
	File      string `json:"file"`
	Size      int    `json:"size"`
	Integrity string `json:"integrity"`
}

type fetchJSLockfile struct {
	Libraries []fetchJSLib `json:"libraries"`
}

type fetchJSResult struct {
	cached bool
	err    error
}

var sha384Prefix = "sha384-"

// NOTE(nico): Unlike previous versions of fetchjs, there is no default paths for
// the lockfile path yet. After I build more of the lib, I will see
// what makes the most sense to provide sensible defaults
func runFetchJS(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: fetchjs [path-to-lockfile]")
		return errUsage
	}
	lockPath := args[0]

	client := &http.Client{Timeout: 30 * time.Second}
	data, err := os.ReadFile(lockPath)
	if err != nil {
		return fmt.Errorf("read lockfile %s: %w", lockPath, err)
	}

	var lockfile fetchJSLockfile
	if err := json.Unmarshal(data, &lockfile); err != nil {
		return fmt.Errorf("parse lockfile %s: %w", lockPath, err)
	}

	if err := lockfile.validate(); err != nil {
		return err
	}

	var wg sync.WaitGroup
	results := make([]fetchJSResult, len(lockfile.Libraries))

	outDir := filepath.Dir(lockPath)
	for i, l := range lockfile.Libraries {
		wg.Go(func() {
			results[i].cached, results[i].err = l.fetch(ctx, client, outDir)
		})
	}

	wg.Wait()

	var fetchJSErr error
	for i, l := range lockfile.Libraries {
		if results[i].err == nil {
			status := "ok"
			if results[i].cached {
				status = "cached"
			}
			fmt.Fprintf(stdout, "[%s %s] %s -> %s\n", l.Name, l.Version, status, l.File)
		} else {
			fetchJSErr = errors.Join(
				fetchJSErr, fmt.Errorf("[%s %s] %w", l.Name, l.Version, results[i].err),
			)
		}
	}

	return fetchJSErr
}

func (l *fetchJSLockfile) validate() error {
	seen := make(map[string]struct{}, len(l.Libraries))

	for _, lib := range l.Libraries {
		name := filepath.Base(lib.File)
		if name == "." || name == ".." || name != lib.File {
			return fmt.Errorf("invalid file name %q", lib.File)
		}

		if lib.Size <= 0 {
			return fmt.Errorf("lockfile entry %s has no size", name)
		}

		if len(lib.Integrity) == 0 || strings.HasPrefix(lib.Integrity, sha384Prefix) {
			return fmt.Errorf("lockfile entry %s has no integrity string or an invalid one", name)
		}

		if len(lib.URL) == 0 {
			return fmt.Errorf("lockfile entry %s has no download url", name)
		}

		if _, exist := seen[name]; exist {
			return fmt.Errorf("lockfile entry %s is a duplicate", name)
		}
		seen[name] = struct{}{}
	}

	return nil
}

func (l *fetchJSLib) fetch(ctx context.Context, client *http.Client, outDir string) (cached bool, err error) {
	name := filepath.Base(l.File)
	dst := filepath.Join(outDir, name)

	// The library is already on disk
	if body, err := os.ReadFile(dst); err == nil && l.verify(body) == nil {
		return true, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.URL, nil)
	if err != nil {
		return false, fmt.Errorf("new request %s: %w", l.URL, err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return false, fmt.Errorf("GET %s: %w", l.URL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("GET %s: HTTP %d", l.URL, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, int64(l.Size)+1))
	if err != nil {
		return false, fmt.Errorf("read body: %w", err)
	}

	if err := l.verify(body); err != nil {
		return false, err
	}

	tmp, err := os.CreateTemp(outDir, name+".*.temp")
	if err != nil {
		return false, fmt.Errorf("create temp: %w", err)
	}

	tmpPath := tmp.Name()
	if _, err := tmp.Write(body); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return false, fmt.Errorf("write temp: %w", err)
	}

	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return false, fmt.Errorf("close temp: %w", err)
	}

	if err := os.Chmod(tmpPath, 0o644); err != nil {
		os.Remove(tmpPath)
		return false, fmt.Errorf("chmod temp: %w", err)
	}

	if err := os.Rename(tmpPath, dst); err != nil {
		os.Remove(tmpPath)
		return false, fmt.Errorf("rename: %w", err)
	}

	return false, nil
}

func (l *fetchJSLib) verify(body []byte) error {
	if len(body) != l.Size {
		return fmt.Errorf("size mismatch: got %d, want %d", len(body), l.Size)
	}

	sum := sha512.Sum384(body)
	got := sha384Prefix + base64.StdEncoding.EncodeToString(sum[:])

	if got != l.Integrity {
		return fmt.Errorf("integrity mismatch:\n  got:  %s\n  want: %s", got, l.Integrity)
	}
	return nil
}
