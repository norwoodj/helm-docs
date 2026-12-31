// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type Diagnostics struct {
	Discovered      int      `json:"discovered"`
	Attempted       int      `json:"attempted"`
	Skipped         []string `json:"skipped"`
	Warnings        int      `json:"warnings"`
	Errors          int      `json:"errors"`
	GenerationError string   `json:"generationError,omitempty"`
}

func valuesFileFromArgs(args []string) string {
	valuesFile := "values.yaml"
	for i, arg := range args {
		flag, value, inline := strings.Cut(arg, "=")
		if flag != "-f" && flag != "--values-file" {
			continue
		}
		if inline {
			valuesFile = value
		} else if i+1 < len(args) {
			valuesFile = args[i+1]
		}
	}
	return path.Clean(strings.ReplaceAll(valuesFile, `\`, "/"))
}

func parseDiagnostics(filename, valuesFile string) (*Diagnostics, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	reader := bufio.NewReader(file)
	d := &Diagnostics{Discovered: -1, Skipped: []string{}}
	for {
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return nil, err
		}
		if _, tail, ok := strings.Cut(line, "Found Chart directories ["); ok {
			if dirs, _, closed := strings.Cut(tail, "]"); closed {
				d.Discovered = 0
				if strings.TrimSpace(dirs) != "" {
					d.Discovered = 1 + strings.Count(dirs, ", ")
				}
			}
		}
		if strings.Contains(line, "Generating README Documentation for chart ") {
			d.Attempted++
		}
		_, tail, parseFailure := strings.Cut(line, "Error parsing information for chart ")
		if parseFailure {
			if dir, _, ok := strings.Cut(tail, ", skipping:"); ok {
				d.Skipped = append(d.Skipped, path.Clean(strings.ReplaceAll(dir, `\`, "/")))
			}
		}
		if strings.Contains(line, "level=warning") {
			d.Warnings++
		}
		if strings.Contains(line, "level=error") {
			d.Errors++
		}
		if d.GenerationError == "" && generationFailed(line, parseFailure, valuesFile) {
			d.GenerationError = strings.Clone(strings.TrimSpace(line[:min(len(line), 1024)]))
		}
		if err == io.EOF {
			break
		}
	}
	slices.Sort(d.Skipped)
	d.Skipped = slices.Compact(d.Skipped)
	return d, nil
}

func generationFailed(line string, parseFailure bool, valuesFile string) bool {
	if parseFailure {
		_, reason, _ := strings.Cut(line, ", skipping: ")
		filename, _, missing := strings.Cut(reason, ": no such file or directory")
		if !missing {
			return true
		}
		filename = strings.TrimPrefix(strings.TrimPrefix(filename, "stat "), "open ")
		filename = path.Clean(strings.ReplaceAll(filename, `\`, "/"))
		return filename != valuesFile && !strings.HasSuffix(filename, "/"+valuesFile)
	}
	// v1.16.1 reports these failures as warnings and can still exit successfully.
	for _, message := range []string{
		"Error generating gotemplates for chart ",
		"Error generating template data for chart ",
		"Could not open chart README file ",
		"Error closing documentation file ",
		"Error generating documentation for chart ",
		"Error generating documentation file for chart ",
		"Error evaluating dependency values for chart ",
	} {
		if strings.Contains(line, message) {
			return true
		}
	}
	return false
}

func (d Diagnostics) verify(expected *Expectations) error {
	if expected != nil && expected.Discovered > 0 {
		if d.Discovered != expected.Discovered {
			return fmt.Errorf("discovered %d charts, expected %d", d.Discovered, expected.Discovered)
		}
	} else if d.Discovered <= 0 || d.Attempted <= 0 {
		return fmt.Errorf("insufficient coverage: discovered %d, attempted %d", d.Discovered, d.Attempted)
	}
	if expected != nil && !slices.Equal(expected.Skipped, d.Skipped) {
		return fmt.Errorf("skipped %v, expected %v", d.Skipped, expected.Skipped)
	}
	return nil
}

type Stage struct {
	Status       string       `json:"status"`
	ExitCode     *int         `json:"exitCode"`
	Duration     string       `json:"duration"`
	Error        string       `json:"error,omitempty"`
	Diagnostics  *Diagnostics `json:"diagnostics,omitempty"`
	MutatedPaths []string     `json:"mutatedPaths,omitempty"`
	LogPrefix    string       `json:"logPrefix,omitempty"`
}

func (s *Stage) run(ctx context.Context, fn func() error) {
	start := time.Now()
	err := fn()
	s.Duration = time.Since(start).String()
	s.Status = "passed"
	if ctx.Err() != nil {
		err = errors.Join(ctx.Err(), err)
		s.Status = "timed_out"
	} else if err != nil {
		s.Status = "failed"
	}
	if err != nil {
		s.Error = err.Error()
	}
}

type Result struct {
	Name                   string  `json:"name"`
	Repo                   string  `json:"repo"`
	Commit                 string  `json:"commit"`
	Passed                 bool    `json:"passed"`
	Checkout               Stage   `json:"checkout"`
	CheckoutTransient      bool    `json:"checkoutTransient,omitempty"`
	FetchExitCodes         []int   `json:"fetchExitCodes"`
	Candidate              Stage   `json:"candidate"`
	Check                  Stage   `json:"check"`
	CheckDiff              Stage   `json:"checkDiff"`
	CheckMutatedTree       bool    `json:"checkMutatedTree"`
	CheckDiffOnMutatedTree bool    `json:"checkDiffOnMutatedTree"`
	Baseline               Stage   `json:"baseline"`
	BaselineIncomplete     bool    `json:"baselineIncomplete"`
	Comparison             Stage   `json:"comparison"`
	Changes                Changes `json:"changes"`
	ModifiedFromUpstream   int     `json:"modifiedFromUpstream"`
}

type repoRun struct {
	cfg                              Config
	entry                            Repository
	dir, source, candidate, baseline string
	result                           *Result
}

func (r *repoRun) logPrefix(name string) string {
	return filepath.Join(r.cfg.OutputDir, "logs", r.entry.Name+"-"+name)
}

func (r *repoRun) helmDocs(ctx context.Context, s *Stage, label, dir, bin string, extra ...string) error {
	prefix := r.logPrefix(label)
	s.LogPrefix = filepath.Base(prefix)
	args := slices.Concat(r.entry.Args, extra)
	code, err := command(ctx, dir, prefix, bin, args...)
	s.ExitCode = &code
	diagnostics, parseErr := parseDiagnostics(prefix+".stderr.log", valuesFileFromArgs(r.entry.Args))
	s.Diagnostics = diagnostics
	if len(extra) > 0 {
		info, statErr := os.Stat(prefix + ".stdout.log")
		if statErr != nil {
			return errors.Join(err, statErr)
		}
		if info.Size() != 0 {
			err = errors.Join(err, fmt.Errorf("expected empty stdout, got %d bytes", info.Size()))
		}
	}
	return errors.Join(err, parseErr)
}

func runRepository(parent context.Context, cfg Config, runDir string, entry Repository) Result {
	ctx, cancel := context.WithTimeout(parent, cfg.RepoTimeout)
	defer cancel()
	result := Result{Name: entry.Name, Repo: entry.Repo, Commit: entry.Commit}
	dir := filepath.Join(runDir, entry.Name)
	r := repoRun{
		cfg: cfg, entry: entry, dir: dir, result: &result,
		source:    filepath.Join(dir, "source"),
		candidate: filepath.Join(dir, "candidate"),
		baseline:  filepath.Join(dir, "baseline"),
	}
	for _, stage := range result.stages() {
		stage.Status = "not_run"
	}
	if cfg.BaselineBin == "" {
		result.Baseline.Status = "skipped"
		result.Comparison.Status = "skipped"
	}
	var upstream tree
	result.Checkout.run(ctx, func() error {
		if err := os.Mkdir(dir, 0o750); err != nil {
			return err
		}
		if err := r.checkout(ctx, &result.Checkout); err != nil {
			return err
		}
		var err error
		upstream, err = snapshot(ctx, r.source)
		return err
	})
	if result.Checkout.Status != "passed" {
		return result
	}
	generated := r.generate(ctx, upstream)
	if generated != nil && ctx.Err() == nil {
		r.check(ctx, generated)
	}
	if cfg.BaselineBin != "" && ctx.Err() == nil {
		r.compareBaseline(ctx, generated)
	}
	result.Passed = true
	for _, stage := range result.stages() {
		if stage.Status != "passed" && stage.Status != "skipped" {
			result.Passed = false
		}
	}
	return result
}

func (r *repoRun) generate(ctx context.Context, upstream tree) tree {
	var generated tree
	s := &r.result.Candidate
	s.run(ctx, func() error {
		if err := copyTree(ctx, r.source, r.candidate); err != nil {
			return err
		}
		if err := r.helmDocs(ctx, s, "candidate", r.candidate, r.cfg.CandidateBin); err != nil {
			return err
		}
		var err error
		generated, err = snapshot(ctx, r.candidate)
		if err != nil {
			return err
		}
		r.result.ModifiedFromUpstream = len(compare(upstream, generated).paths())
		// Keep the generation output available for comparison even if a check rewrites files.
		if r.cfg.BaselineBin != "" {
			if err = copyTree(ctx, r.candidate, filepath.Join(r.dir, "generated")); err != nil {
				generated = nil
				return err
			}
		}
		return s.Diagnostics.verify(r.entry.Expected)
	})
	return generated
}

func (r *repoRun) check(ctx context.Context, before tree) {
	for _, diff := range []bool{false, true} {
		s, label, args := &r.result.Check, "check", []string{"--check"}
		if diff {
			if ctx.Err() != nil {
				return
			}
			s, label, args = &r.result.CheckDiff, "check-diff", append(args, "--diff")
			r.result.CheckDiffOnMutatedTree = r.result.CheckMutatedTree
		}
		s.run(ctx, func() error {
			runErr := r.helmDocs(ctx, s, label, r.candidate, r.cfg.CandidateBin, args...)
			after, err := snapshot(ctx, r.candidate)
			if err != nil {
				return errors.Join(runErr, err)
			}
			s.MutatedPaths = compare(before, after).paths()
			before = after
			if len(s.MutatedPaths) > 0 {
				if !diff {
					r.result.CheckMutatedTree = true
				}
				return errors.Join(runErr, fmt.Errorf("check modified %d paths, including %s", len(s.MutatedPaths), s.MutatedPaths[0]))
			}
			return runErr
		})
	}
}

func (r *repoRun) compareBaseline(ctx context.Context, generated tree) {
	s := &r.result.Baseline
	s.run(ctx, func() error {
		if err := copyTree(ctx, r.source, r.baseline); err != nil {
			return err
		}
		if err := r.helmDocs(ctx, s, "baseline", r.baseline, r.cfg.BaselineBin); err != nil {
			return err
		}
		d := s.Diagnostics
		if d.Errors > 0 || d.GenerationError != "" {
			return fmt.Errorf("incomplete baseline: %d errors, %s", d.Errors, d.GenerationError)
		}
		return nil
	})
	r.result.BaselineIncomplete = s.Status != "passed"
	if ctx.Err() != nil {
		return
	}
	comparison := &r.result.Comparison
	comparison.run(ctx, func() error {
		if r.result.BaselineIncomplete || generated == nil {
			return fmt.Errorf("cannot compare incomplete generation")
		}
		baseline, err := snapshot(ctx, r.baseline)
		if err != nil {
			return err
		}
		r.result.Changes = compare(baseline, generated)
		if r.result.Check.Status != "passed" || r.result.CheckDiff.Status != "passed" {
			if err = os.Rename(r.candidate, filepath.Join(r.dir, "checked")); err != nil {
				return err
			}
			if err = os.Rename(filepath.Join(r.dir, "generated"), r.candidate); err != nil {
				return err
			}
		}
		return r.writePatch(ctx, comparison, baseline, generated)
	})
}
