package util

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"

	log "github.com/sirupsen/logrus"
	"helm.sh/helm/v4/pkg/ignore"
)

type IgnoreContext struct {
	rules       *ignore.Rules
	relativeDir string
	nested      bool
}

func parseIgnoreFilePathToRules(filename string) (*ignore.Rules, error) {
	ignoreFile, err := os.Open(filename)

	if os.IsNotExist(err) {
		log.Debugf("No ignore file found at %s, using empty ignore rules", filename)
		return ignore.Empty(), nil
	}

	if err != nil {
		return nil, fmt.Errorf("failed to open ignore file at %s: %s", filename, err)
	}
	defer func() {
		if err := ignoreFile.Close(); err != nil {
			log.Warnf("Error closing ignore file %s: %s", filename, err)
		}
	}()

	ignoreRules, err := ignore.Parse(bufio.NewReader(ignoreFile))
	if err != nil {
		return nil, fmt.Errorf("failed to parse ignore rules from file %s: %s", filename, err)
	}

	log.Debugf("Found ignore file at %s, using those ignore rules", filename)
	return ignoreRules, nil
}

func NewIgnoreContext(ignoreFilename string) IgnoreContext {
	root, err := FindGitRepositoryRoot()
	if err != nil {
		root, err = os.Getwd()
		if err != nil {
			log.Warnf("Using empty ignore rules due to error: %s", err)
			return IgnoreContext{rules: ignore.Empty()}
		}
		if physical, err := filepath.EvalSymlinks(root); err == nil {
			root = physical
		}
	}
	if !filepath.IsAbs(ignoreFilename) {
		ignoreFilename = filepath.Join(root, ignoreFilename)
	}

	ignoreRules, err := parseIgnoreFilePathToRules(ignoreFilename)
	if err != nil {
		log.Warnf("Using empty ignore rules due to error: %s", err)
		ignoreRules = ignore.Empty()
	}
	ignoreDir := filepath.Dir(ignoreFilename)
	if physical, err := filepath.EvalSymlinks(ignoreDir); err == nil {
		ignoreDir = physical
	}
	// A root-level ignore file can also filter charts in an external search root.
	rel, err := filepath.Rel(root, ignoreDir)
	return IgnoreContext{
		nested:      err == nil && rel != "." && filepath.IsLocal(rel),
		rules:       ignoreRules,
		relativeDir: ignoreDir,
	}
}

// MatchRoot preserves aliases below the ignore directory even when the
// path to that directory goes through a symlink.
func (i IgnoreContext) MatchRoot(root, resolved string) string {
	if rel, err := filepath.Rel(i.relativeDir, root); err == nil && filepath.IsLocal(rel) {
		return root
	}
	// Find the ignore directory in the caller's path before falling back
	// to a link directly into a subdirectory.
	for dir := filepath.Dir(root); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if physical, err := filepath.EvalSymlinks(dir); err == nil && physical == i.relativeDir {
			rel, err := filepath.Rel(dir, root)
			if err == nil {
				return filepath.Join(i.relativeDir, rel)
			}
		}
	}
	return resolved
}

func (i IgnoreContext) ShouldIgnore(path string, fi os.FileInfo) bool {
	if fi.IsDir() && fi.Name() == ".git" {
		return true
	}
	rel, err := filepath.Rel(i.relativeDir, path)
	if err != nil || (i.nested && !filepath.IsLocal(rel)) {
		return false
	}

	return i.rules.Ignore(filepath.ToSlash(rel), fi)
}
