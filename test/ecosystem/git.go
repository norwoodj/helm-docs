// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func logFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
}

func command(ctx context.Context, dir, prefix, bin string, args ...string) (int, error) {
	stdout, err := logFile(prefix + ".stdout.log")
	if err != nil {
		return -1, err
	}
	stderr, err := logFile(prefix + ".stderr.log")
	if err != nil {
		_ = stdout.Close()
		return -1, err
	}
	// #nosec G204 -- git or a validated local executable, with separate arguments and no shell.
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	env := cmd.Environ()
	cmd.Env = []string{"GIT_TERMINAL_PROMPT=0"}
	for _, item := range env {
		if !strings.HasPrefix(item, "HELM_DOCS_") && !strings.HasPrefix(item, "GIT_TERMINAL_PROMPT=") {
			cmd.Env = append(cmd.Env, item)
		}
	}
	err = cmd.Run()
	return cmd.ProcessState.ExitCode(), errors.Join(err, stdout.Close(), stderr.Close())
}

func transientFetch(message string) bool {
	message = strings.ToLower(message)
	for _, permanent := range []string{
		"not our ref", "bad object", "does not appear to be a git repository",
		"no such file or directory", "repository not found",
	} {
		if strings.Contains(message, permanent) {
			return false
		}
	}
	for _, transient := range []string{
		"connection reset", "connection timed out", "operation timed out", "could not resolve host",
		"failed to connect", "early eof", "remote end hung up", "unexpected disconnect", "http/2 stream",
		"http 429", "http 500", "http 502", "http 503", "http 504",
		"error: 429", "error: 500", "error: 502", "error: 503", "error: 504",
	} {
		if strings.Contains(message, transient) {
			return true
		}
	}
	return false
}

func (r *repoRun) checkout(ctx context.Context, stage *Stage) error {
	git := func(label string, args ...string) error {
		prefix := r.logPrefix(label)
		code, err := command(ctx, r.dir, prefix, "git", args...)
		stage.ExitCode = &code
		if err != nil {
			stage.LogPrefix = filepath.Base(prefix)
			return fmt.Errorf("git %s: %w: %s", label, err, excerpt(prefix+".stderr.log", 2048))
		}
		return nil
	}
	if err := git("init", "init", "--quiet", r.source); err != nil {
		return err
	}
	if err := git("remote", "-C", r.source, "remote", "add", "origin", "--", r.entry.cloneURL()); err != nil {
		return err
	}
	for attempt := 1; attempt <= 3; attempt++ {
		err := git(fmt.Sprintf("fetch-%d", attempt), "-C", r.source, "-c", "core.hooksPath=/dev/null", "fetch", "--no-tags", "--depth=1", "origin", r.entry.Commit)
		r.result.FetchExitCodes = append(r.result.FetchExitCodes, *stage.ExitCode)
		r.result.CheckoutTransient = err != nil && (ctx.Err() != nil || transientFetch(err.Error()))
		if err == nil {
			stage.LogPrefix = ""
			break
		}
		if attempt == 3 || ctx.Err() != nil || !r.result.CheckoutTransient {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt) * time.Second):
		}
	}
	if err := git("checkout", "-C", r.source, "-c", "core.hooksPath=/dev/null", "checkout", "--detach", "--quiet", "FETCH_HEAD"); err != nil {
		return err
	}
	if err := git("head", "-C", r.source, "rev-parse", "HEAD"); err != nil {
		return err
	}
	got := strings.TrimSpace(excerpt(r.logPrefix("head")+".stdout.log", 128))
	if got != r.entry.Commit {
		return fmt.Errorf("commit mismatch: expected %s, got %s", r.entry.Commit, got)
	}
	return nil
}

func (r *repoRun) writePatch(ctx context.Context, stage *Stage, before, after tree) error {
	patch, err := logFile(filepath.Join(r.cfg.OutputDir, "diffs", r.entry.Name+".patch"))
	if err != nil {
		return err
	}
	writer := bufio.NewWriter(patch)
	for _, path := range r.result.Changes.paths() {
		if err = ctx.Err(); err != nil {
			break
		}
		old, had := before[path]
		current, has := after[path]
		// Git tracks only the executable bit on regular files.
		modeOnly := had && has && old.Mode.IsRegular() && current.Mode.IsRegular() &&
			old.Digest == current.Digest && old.Mode != current.Mode
		if modeOnly || old.Mode&os.ModeSymlink != 0 || current.Mode&os.ModeSymlink != 0 {
			_, err = fmt.Fprintf(writer, "diff --git a/%s b/%s\n--- a/%s\n+++ b/%s\n@@ -1 +1 @@\n-%s\n+%s\n",
				path, path, path, path, old.describe(), current.describe())
			if err != nil {
				break
			}
			continue
		}
		left, right := "baseline/"+path, "candidate/"+path
		if !had {
			left = os.DevNull
		}
		if !has {
			right = os.DevNull
		}
		prefix := r.logPrefix("comparison")
		stage.LogPrefix = filepath.Base(prefix)
		code, runErr := command(ctx, r.dir, prefix, "git", "diff", "--no-index", "--no-color", "--", left, right)
		stage.ExitCode = &code
		stderr := excerpt(prefix+".stderr.log", 2048)
		var exitErr *exec.ExitError
		if code != 1 || !errors.As(runErr, &exitErr) || stderr != "" {
			err = fmt.Errorf("git diff %s exited %d (%v): %s", path, code, runErr, stderr)
			break
		}
		if err = appendPatch(writer, prefix+".stdout.log"); err != nil {
			break
		}
	}
	return errors.Join(err, writer.Flush(), patch.Close())
}

// Only rewrite the patch headers. A hunk may contain the same prefixes as literal chart data.
func appendPatch(w io.Writer, filename string) error {
	file, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	reader := bufio.NewReader(file)
	for first := true; ; first = false {
		line, err := reader.ReadString('\n')
		if first && line == "" {
			return fmt.Errorf("empty git diff output")
		}
		if err != nil && err != io.EOF {
			return err
		}
		if strings.HasPrefix(line, "@@") {
			if _, err := io.WriteString(w, line); err != nil {
				return err
			}
			_, err = io.Copy(w, reader)
			return err
		}
		line = headerPrefixes.Replace(line)
		if _, writeErr := io.WriteString(w, line); writeErr != nil {
			return writeErr
		}
		if err == io.EOF {
			return nil
		}
	}
}

var headerPrefixes = strings.NewReplacer(
	" a/baseline/", " a/", " a/candidate/", " a/", " b/baseline/", " b/", " b/candidate/", " b/",
	"\"a/baseline/", "\"a/", "\"a/candidate/", "\"a/", "\"b/baseline/", "\"b/", "\"b/candidate/", "\"b/",
)
