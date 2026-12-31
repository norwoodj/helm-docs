// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func prepareOutputDir(dir string) error {
	for _, name := range []string{"results.json", "summary.md"} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	for _, sub := range []struct {
		dir      string
		suffixes []string
	}{
		{"logs", []string{".stdout.log", ".stderr.log"}},
		{"diffs", []string{".patch"}},
	} {
		subdir := filepath.Join(dir, sub.dir)
		if err := os.MkdirAll(subdir, 0o750); err != nil {
			return err
		}
		entries, err := os.ReadDir(subdir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if !entry.Type().IsRegular() {
				continue
			}
			for _, suffix := range sub.suffixes {
				if strings.HasSuffix(entry.Name(), suffix) {
					if err := os.Remove(filepath.Join(subdir, entry.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
						return err
					}
					break
				}
			}
		}
	}
	return nil
}

type Report struct {
	Versions
	ManifestPath string    `json:"manifestPath"`
	Passed       bool      `json:"passed"`
	StartedAt    time.Time `json:"startedAt"`
	Duration     string    `json:"duration"`
	Repositories []Result  `json:"repositories"`
}

func (report Report) write(cfg Config) error {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(cfg.OutputDir, "results.json"), append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(cfg.OutputDir, "summary.md"), []byte(report.RenderMarkdown(cfg)), 0o600)
}

func (r *Result) stages() []*Stage {
	return []*Stage{&r.Checkout, &r.Candidate, &r.Check, &r.CheckDiff, &r.Baseline, &r.Comparison}
}

func excerpt(filename string, limit int) string {
	f, err := os.Open(filename)
	if err != nil {
		return err.Error()
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)))
	if err != nil {
		return err.Error()
	}
	return strings.ToValidUTF8(string(data), "")
}

func cell(value string) string {
	value = strings.ToValidUTF8(value, "")
	return strings.NewReplacer("\\", "\\\\", "|", "\\|", "\r\n", "<br>", "\n", "<br>", "\r", "<br>").Replace(html.EscapeString(value))
}

func fenced(language, content string) string {
	longest, run := 2, 0
	for _, ch := range content {
		if ch == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	fence := strings.Repeat("`", longest+1)
	return "\n" + fence + language + "\n" + strings.TrimSuffix(content, "\n") + "\n" + fence + "\n\n"
}

func (s Stage) label() string {
	if s.ExitCode == nil {
		return s.Status
	}
	return s.Status + " (" + strconv.Itoa(*s.ExitCode) + ")"
}

func (r Result) row() string {
	discovery := "—"
	if d := r.Candidate.Diagnostics; d != nil {
		discovery = fmt.Sprintf("%d / %d / %d", d.Discovered, d.Attempted, len(d.Skipped))
	}
	changes := "—"
	if r.Comparison.Status == "passed" {
		changes = fmt.Sprintf("+%d / -%d / %d", len(r.Changes.Added), len(r.Changes.Removed), len(r.Changes.Changed))
	}
	return fmt.Sprintf("| %s | %s | %s | %s | %s | %s | %s | %s | %s |\n", cell(r.Name), r.Checkout.label(), r.Candidate.label(), discovery, r.Check.label(), r.CheckDiff.label(), r.Baseline.label(), r.Comparison.Status, changes)
}

func (r *Result) failureHint(s *Stage) string {
	switch s {
	case &r.Checkout:
		if r.CheckoutTransient {
			return "Temporary git fetch failure. CI retries exit 75 when all failures are temporary fetch errors."
		}
		return "Verify the repository URL and 40-character commit SHA in `test/ecosystem/corpus.yaml`."
	case &r.Candidate:
		if strings.HasPrefix(s.Error, "discovered ") || strings.HasPrefix(s.Error, "skipped ") || strings.HasPrefix(s.Error, "insufficient coverage") {
			return "Check chart discovery and skipped paths. Update `expected` in `test/ecosystem/corpus.yaml` only for intentional changes."
		}
		return "Check the generation error and the end of stderr."
	case &r.Check, &r.CheckDiff:
		if s.ExitCode != nil && *s.ExitCode == 1 {
			return "Inspect the final error in stderr to see why `--check` failed."
		}
		if (s.ExitCode != nil && *s.ExitCode == 2) || strings.Contains(s.Error, "expected empty stdout") {
			return "Generation and `--check` disagree. Inspect the diff for unstable output."
		}
		if len(s.MutatedPaths) > 0 {
			return ""
		}
		return "Inspect the check logs and repository timeout."
	case &r.Baseline:
		return "Baseline generation was incomplete. Check stderr and verify the baseline supports these charts and flags."
	default:
		return "Verify both generations completed, then check git diff errors for the failed patch."
	}
}

func (report Report) RenderMarkdown(cfg Config) string {
	var out strings.Builder
	status := "FAIL"
	if report.Passed {
		status = "PASS"
	}
	fmt.Fprintf(&out, "# Ecosystem regression tests — %s\n\nCandidate %s %s %s  \nBaseline %s %s %s  \nStarted %s · Duration %s\n\n", status, cell(report.CandidateLabel), cell(report.CandidateRef), cell(report.CandidateSHA), cell(report.BaselineLabel), cell(report.BaselineRef), cell(report.BaselineSHA), report.StartedAt.Format(time.RFC3339), report.Duration)
	out.WriteString("| Repository | Checkout | Generate | Found / attempted / skipped | --check | --check --diff | Baseline | Compare | Added / removed / changed |\n|---|---|---|---|---|---|---|---|---|\n")
	for _, r := range report.Repositories {
		out.WriteString(r.row())
	}
	out.WriteString("\n")
	type failureLog struct {
		logPrefix string
		checkDiff bool
	}
	var failureLogs []failureLog
	for _, r := range report.Repositories {
		if r.Passed {
			continue
		}
		labels := []string{"checkout", "generate", "--check", "--check --diff", "baseline", "comparison"}
		fmt.Fprintf(&out, "## %s failed\n\n", cell(r.Name))
		for i, s := range r.stages() {
			if s.Status != "failed" && s.Status != "timed_out" {
				continue
			}
			fmt.Fprintf(&out, "- %s %s — %s\n", labels[i], s.label(), cell(s.Error[:min(len(s.Error), 512)]))
			if hint := r.failureHint(s); hint != "" {
				fmt.Fprintf(&out, "  - %s\n", hint)
			}
			if len(s.MutatedPaths) > 0 {
				fmt.Fprintf(&out, "  - `--check` must be read-only. Modified paths: %s\n", cell(strings.Join(s.MutatedPaths, ", ")))
			}
			if s.LogPrefix != "" {
				failureLogs = append(failureLogs, failureLog{s.LogPrefix, s == &r.CheckDiff})
			}
		}
		fmt.Fprintf(&out, "\nReproduce locally: `make test-ecosystem ECOSYSTEM_ARGS='--repos %s --keep-work-dir'`\n\n", r.Name)
		if r.BaselineIncomplete || r.Comparison.Status == "failed" {
			out.WriteString("Add `--baseline /path/to/helm-docs` to ECOSYSTEM_ARGS to compare with the baseline above.\n\n")
		}
	}
	const notice = "\nSummary truncated. Run locally for results.json, logs/ and diffs/*.patch.\n"
	if out.Len()+len(notice) > cfg.MaxSummaryBytes {
		if cfg.MaxSummaryBytes < len(notice) {
			return notice[1:min(len(notice), cfg.MaxSummaryBytes+1)]
		}
		head := out.String()[:cfg.MaxSummaryBytes-len(notice)]
		return strings.ToValidUTF8(head, "") + notice
	}
	truncated := false
	remaining := func() int { return cfg.MaxSummaryBytes - out.Len() - len(notice) }
	add := func(block string) bool {
		if len(block) > remaining() {
			truncated = true
			return false
		}
		out.WriteString(block)
		return true
	}
	if len(failureLogs) > 0 && add("## Failure logs\n\n") {
		for _, log := range failureLogs {
			if remaining() == 0 {
				return out.String() + notice
			}
			prefix := filepath.Join(cfg.OutputDir, "logs", log.logPrefix)
			heading := "### " + cell(log.logPrefix)
			language := "text"
			if log.checkDiff {
				language = "diff"
			}
			stdout := excerpt(prefix+".stdout.log", 8192)
			if stdout != "" && !add(heading+" stdout\n"+fenced(language, stdout)) {
				return out.String() + notice
			}
			if remaining() == 0 {
				return out.String() + notice
			}
			stderr := errorTail(prefix + ".stderr.log")
			if stderr != "" && !add(heading+" stderr\n"+fenced("text", stderr)) {
				return out.String() + notice
			}
		}
	}
	for _, r := range report.Repositories {
		if d := r.Candidate.Diagnostics; d != nil && len(d.Skipped) > 0 {
			add(fmt.Sprintf("%s skipped %s\n\n", cell(r.Name), cell(strings.Join(d.Skipped, ", "))))
		}
		if r.Comparison.Status != "passed" {
			continue
		}
		paths := r.Changes.paths()
		if len(paths) == 0 {
			continue
		}
		patch := "diffs/" + r.Name + ".patch"
		if !add(fmt.Sprintf("## %s\n\nLocal runs with `--baseline` write the full patch to `%s` in the report directory.\n\n", cell(r.Name), patch)) {
			break
		}
		for _, name := range paths[:min(len(paths), cfg.MaxListedFiles)] {
			if !add("- " + cell(name) + "\n") {
				break
			}
		}
		if len(paths) > cfg.MaxListedFiles {
			add("- File list truncated.\n")
		}
		if cfg.MaxSampleLines == 0 {
			continue
		}
		sample, limited := patchSample(filepath.Join(cfg.OutputDir, patch), cfg.MaxSampleLines, remaining())
		block := "\n<details><summary>Baseline → candidate</summary>\n" + fenced("diff", sample) + "</details>\n\n"
		if sample == "" || !add(block) || limited {
			add("\nSample truncated. See `" + patch + "` in the local report.\n\n")
		}
	}
	if truncated {
		out.WriteString(notice)
	}
	return out.String()
}

// helm-docs prints the final CLI error after discovery and per-chart progress.
func errorTail(filename string) string {
	file, err := os.Open(filename)
	if err != nil {
		return err.Error()
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return err.Error()
	}
	data, err := io.ReadAll(io.NewSectionReader(file, max(0, info.Size()-4096), 4096))
	if err != nil {
		return err.Error()
	}
	text := strings.ToValidUTF8(string(data), "")
	if index := strings.LastIndex(text, "\nError:"); index >= 0 {
		return text[index+1:]
	}
	return text
}

func patchSample(filename string, lines, budget int) (string, bool) {
	file, err := os.Open(filename)
	if err != nil {
		return "", true
	}
	defer func() { _ = file.Close() }()
	reader := bufio.NewReader(io.LimitReader(file, int64(budget)+1))
	var sample strings.Builder
	for range lines {
		line, err := reader.ReadString('\n')
		if sample.Len()+len(line) > budget {
			return sample.String(), true
		}
		sample.WriteString(line)
		if err != nil {
			return sample.String(), err != io.EOF
		}
	}
	_, err = reader.Peek(1)
	return sample.String(), err == nil
}
