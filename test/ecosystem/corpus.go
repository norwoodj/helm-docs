// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

type Corpus struct {
	Version      int
	Repositories []Repository
}

type Repository struct {
	Name     string
	Repo     string
	URL      yaml.Node
	Commit   string
	Args     []string
	Expected *Expectations
}

type Expectations struct {
	Discovered int
	Skipped    []string
}

var (
	validName  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	githubRepo = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	fullSHA    = regexp.MustCompile(`^[0-9a-f]{40}$`)
	drivePath  = regexp.MustCompile(`^[A-Za-z]:`)
)

func loadCorpus(filename string) (Corpus, error) {
	var corpus Corpus
	file, err := os.Open(filename)
	if err != nil {
		return corpus, err
	}
	defer func() { _ = file.Close() }()
	decoder := yaml.NewDecoder(file)
	decoder.KnownFields(true)
	if err := decoder.Decode(&corpus); err != nil {
		return corpus, err
	}
	if err := decoder.Decode(new(yaml.Node)); err != io.EOF {
		return corpus, fmt.Errorf("expected a single manifest document")
	}
	if corpus.Version != 1 || len(corpus.Repositories) == 0 {
		return corpus, fmt.Errorf("expected version 1 and at least one repository")
	}
	seen := make(map[string]bool)
	for i := range corpus.Repositories {
		entry := &corpus.Repositories[i]
		if !validName.MatchString(entry.Name) || seen[entry.Name] {
			return corpus, fmt.Errorf("invalid or duplicate name %q", entry.Name)
		}
		seen[entry.Name] = true
		if err := entry.validate(); err != nil {
			return corpus, fmt.Errorf("%s: %w", entry.Name, err)
		}
	}
	return corpus, nil
}

func (entry Repository) cloneURL() string {
	if entry.URL.Kind != 0 {
		return entry.URL.Value
	}
	return "https://github.com/" + entry.Repo + ".git"
}

func (entry Repository) validate() error {
	if strings.TrimSpace(entry.Repo) == "" || (entry.URL.Kind == 0 && !githubRepo.MatchString(entry.Repo)) {
		return fmt.Errorf("invalid repo %q", entry.Repo)
	}
	if entry.URL.Kind != 0 {
		url := strings.TrimSpace(entry.URL.Value)
		if entry.URL.Tag != "!!str" || url == "" || strings.HasPrefix(url, "-") {
			return fmt.Errorf("invalid url")
		}
	}
	if !fullSHA.MatchString(entry.Commit) {
		return fmt.Errorf("expected a full lowercase commit SHA")
	}
	if err := validateArgs(entry.Args); err != nil {
		return err
	}
	if entry.Expected == nil {
		return nil
	}
	if entry.Expected.Discovered < 0 {
		return fmt.Errorf("negative discovery count")
	}
	seen := make(map[string]bool)
	for i, raw := range entry.Expected.Skipped {
		slash := strings.ReplaceAll(raw, `\`, "/")
		clean := path.Clean(slash)
		if strings.TrimSpace(raw) == "" || path.IsAbs(slash) || drivePath.MatchString(clean) || slices.Contains(strings.Split(slash, "/"), "..") || seen[clean] {
			return fmt.Errorf("invalid or duplicate skipped path %q", raw)
		}
		seen[clean] = true
		entry.Expected.Skipped[i] = clean
	}
	slices.Sort(entry.Expected.Skipped)
	return nil
}

func validateArgs(args []string) error {
	for i := 0; i < len(args); i++ {
		flag, value, inline := strings.Cut(args[i], "=")
		switch flag {
		case "--document-dependency-values", "-u", "--ignore-non-descriptions", "--include-ignored-values",
			"--omit-parent-defaults", "--inherit-sections", "--require-template-files", "--skip-missing-templates",
			"--documentation-strict-mode", "-x", "--strict-skip-children", "--skip-version-footer", "--skip-footer-version":
			if inline && value != "true" && value != "false" {
				return fmt.Errorf("invalid boolean %q", args[i])
			}
		case "--chart-search-root", "-c", "--chart-version", "--null-default", "--ignore-file", "-i",
			"--output-file", "-o", "--sort-values-order", "-s", "--sort-sections-order", "-r", "--template-files", "-t",
			"--template-left-delimiter", "--template-right-delimiter", "--badge-style", "-b", "--values-file", "-f",
			"--chart-to-generate", "-g", "--documentation-strict-ignore-absent", "-y", "--documentation-strict-ignore-absent-regex", "-z":
			if !inline {
				i++
				if i == len(args) || strings.HasPrefix(args[i], "-") {
					return fmt.Errorf("missing value for %s", flag)
				}
			}
		default:
			return fmt.Errorf("unsupported argument %q", args[i])
		}
	}
	return nil
}

func (c Corpus) Filter(names []string) ([]Repository, error) {
	wanted := make(map[string]bool)
	for _, name := range names {
		wanted[strings.TrimSpace(name)] = true
	}
	var entries []Repository
	for _, entry := range c.Repositories {
		if names == nil || wanted[entry.Name] {
			entries = append(entries, entry)
			delete(wanted, entry.Name)
		}
	}
	for name := range wanted {
		return nil, fmt.Errorf("unknown repository %q", name)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("no repositories selected")
	}
	return entries, nil
}
