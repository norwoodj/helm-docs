// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const exitTempFail = 75 // EX_TEMPFAIL

type Versions struct {
	CandidateLabel string `json:"candidateLabel"`
	CandidateRef   string `json:"candidateRef"`
	CandidateSHA   string `json:"candidateSHA"`
	BaselineLabel  string `json:"baselineLabel"`
	BaselineRef    string `json:"baselineRef"`
	BaselineSHA    string `json:"baselineSHA"`
}

type Config struct {
	Versions
	ManifestPath, CandidateBin, BaselineBin, OutputDir, WorkDir string
	KeepWorkDir                                                 bool
	Repos                                                       []string
	RepoTimeout                                                 time.Duration
	MaxSampleLines, MaxListedFiles, MaxSummaryBytes             int
}

func main() { os.Exit(runCLI(os.Args[1:])) }

func runCLI(args []string) int {
	var cfg Config
	flags := flag.NewFlagSet("ecosystem-e2e", flag.ContinueOnError)
	flags.StringVar(&cfg.ManifestPath, "manifest", "test/ecosystem/corpus.yaml", "corpus manifest")
	flags.StringVar(&cfg.CandidateBin, "candidate", "", "candidate helm-docs executable (required)")
	flags.StringVar(&cfg.CandidateLabel, "candidate-label", "candidate", "candidate label")
	flags.StringVar(&cfg.CandidateRef, "candidate-ref", "", "candidate Git ref")
	flags.StringVar(&cfg.CandidateSHA, "candidate-sha", "", "candidate commit")
	flags.StringVar(&cfg.BaselineBin, "baseline", "", "optional baseline helm-docs executable")
	flags.StringVar(&cfg.BaselineLabel, "baseline-label", "baseline", "baseline label")
	flags.StringVar(&cfg.BaselineRef, "baseline-ref", "", "baseline Git ref")
	flags.StringVar(&cfg.BaselineSHA, "baseline-sha", "", "baseline commit")
	flags.StringVar(&cfg.OutputDir, "output-dir", "ecosystem-e2e-report", "report directory")
	flags.StringVar(&cfg.WorkDir, "work-dir", "", "parent of the temporary run directory")
	flags.BoolVar(&cfg.KeepWorkDir, "keep-work-dir", false, "retain checkout copies")
	flags.Func("repos", "comma-separated repository names", func(value string) error { cfg.Repos = strings.Split(value, ","); return nil })
	flags.DurationVar(&cfg.RepoTimeout, "timeout", 10*time.Minute, "time budget per repository")
	flags.IntVar(&cfg.MaxSampleLines, "max-sample-lines", 120, "sample lines per patch")
	flags.IntVar(&cfg.MaxListedFiles, "max-listed-files", 20, "listed paths per repository")
	flags.IntVar(&cfg.MaxSummaryBytes, "max-summary-bytes", 262144, "Markdown summary byte budget")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 1
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected positional arguments")
		return 1
	}
	report, err := run(context.Background(), cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return report.exitCode()
}

func (report Report) exitCode() int {
	if report.Passed {
		return 0
	}
	code := 1
	for _, r := range report.Repositories {
		if r.Passed {
			continue
		}
		if r.Checkout.Status == "passed" || !r.CheckoutTransient {
			return 1
		}
		code = exitTempFail
	}
	return code
}

func (cfg *Config) prepare() error {
	if cfg.RepoTimeout <= 0 || cfg.MaxSummaryBytes <= 0 || cfg.MaxSampleLines < 0 || cfg.MaxListedFiles < 0 {
		return fmt.Errorf("invalid timeout or summary limits")
	}
	if cfg.CandidateBin == "" || cfg.ManifestPath == "" || cfg.OutputDir == "" {
		return fmt.Errorf("candidate, manifest and output directory are required")
	}
	for _, path := range []*string{&cfg.CandidateBin, &cfg.BaselineBin, &cfg.ManifestPath, &cfg.OutputDir, &cfg.WorkDir} {
		if *path == "" {
			continue
		}
		abs, err := filepath.Abs(*path)
		if err != nil {
			return err
		}
		*path = abs
	}
	for _, bin := range []string{cfg.CandidateBin, cfg.BaselineBin} {
		if bin == "" {
			continue
		}
		info, err := os.Stat(bin)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
			return fmt.Errorf("expected executable regular file: %s", bin)
		}
	}
	return nil
}

func run(ctx context.Context, cfg Config) (*Report, error) {
	if err := cfg.prepare(); err != nil {
		return nil, err
	}
	corpus, err := loadCorpus(cfg.ManifestPath)
	if err != nil {
		return nil, err
	}
	entries, err := corpus.Filter(cfg.Repos)
	if err != nil {
		return nil, err
	}
	if cfg.WorkDir != "" {
		if err = os.MkdirAll(cfg.WorkDir, 0o750); err != nil {
			return nil, err
		}
	}
	runDir, err := os.MkdirTemp(cfg.WorkDir, "ecosystem-e2e-*")
	if err != nil {
		return nil, err
	}
	if cfg.KeepWorkDir {
		fmt.Println("Work directory:", runDir)
	} else {
		defer func(dir string) {
			if err := os.RemoveAll(dir); err != nil {
				fmt.Fprintln(os.Stderr, "Cleaning up temporary checkout:", err)
			}
		}(runDir)
	}
	if err = os.MkdirAll(cfg.OutputDir, 0o750); err != nil {
		return nil, err
	}
	output, err := filepath.EvalSymlinks(cfg.OutputDir)
	if err != nil {
		return nil, err
	}
	runDir, err = filepath.EvalSymlinks(runDir)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(runDir, output)
	if err != nil || filepath.IsLocal(rel) {
		return nil, fmt.Errorf("output directory must be outside %s", runDir)
	}
	if err = prepareOutputDir(cfg.OutputDir); err != nil {
		return nil, err
	}
	report := &Report{Versions: cfg.Versions, ManifestPath: cfg.ManifestPath, StartedAt: time.Now().UTC(), Passed: true}
	for _, entry := range entries {
		result := runRepository(ctx, cfg, runDir, entry)
		fmt.Printf("%s: passed=%t\n", entry.Name, result.Passed)
		report.Repositories = append(report.Repositories, result)
		report.Passed = report.Passed && result.Passed
	}
	report.Duration = time.Since(report.StartedAt).String()
	return report, report.write(cfg)
}
