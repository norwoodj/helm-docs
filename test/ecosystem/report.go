// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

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
	var failures []Stage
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
			if s.LogPrefix != "" {
				failures = append(failures, *s)
			}
		}
		out.WriteString("\n")
	}
	const notice = "\nSummary truncated. See results.json, logs/ and diffs/*.patch in the artifact.\n"
	if out.Len()+len(notice) > cfg.MaxSummaryBytes {
		if cfg.MaxSummaryBytes < len(notice) {
			return notice[1:min(len(notice), cfg.MaxSummaryBytes+1)]
		}
		head := out.String()[:cfg.MaxSummaryBytes-len(notice)]
		return strings.ToValidUTF8(head, "") + notice
	}
	truncated := false
	add := func(block string) bool {
		if out.Len()+len(block)+len(notice) > cfg.MaxSummaryBytes {
			truncated = true
			return false
		}
		out.WriteString(block)
		return true
	}
	for _, s := range failures {
		prefix := filepath.Join(cfg.OutputDir, "logs", s.LogPrefix)
		sample := excerpt(prefix+".stdout.log", 4096)
		if sample == "" {
			sample = errorTail(prefix + ".stderr.log")
		}
		if sample != "" {
			add("### " + cell(s.LogPrefix) + "\n" + fenced("text", sample))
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
		if !add(fmt.Sprintf("## %s\n\nFull patch in the artifact at `%s`.\n\n", cell(r.Name), patch)) {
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
		sample, limited := patchSample(filepath.Join(cfg.OutputDir, patch), cfg.MaxSampleLines, cfg.MaxSummaryBytes-out.Len()-len(notice))
		block := "\n<details><summary>Baseline → candidate</summary>\n" + fenced("diff", sample) + "</details>\n\n"
		if sample == "" || !add(block) || limited {
			add("\nSample truncated. See `" + patch + "` in the artifact.\n\n")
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
