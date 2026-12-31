// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
)

func copyTree(ctx context.Context, src, dst string) error {
	source, err := os.OpenRoot(src)
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()
	if err = os.Mkdir(dst, 0o750); err != nil {
		return err
	}
	target, err := os.OpenRoot(dst)
	if err != nil {
		return err
	}
	defer func() { _ = target.Close() }()
	return fs.WalkDir(source.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || name == "." {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() {
			return target.Mkdir(name, 0o750)
		}
		if entry.Type()&os.ModeSymlink != 0 {
			link, err := source.Readlink(name)
			if err != nil {
				return err
			}
			return target.Symlink(link, name)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unsupported file %s", name)
		}
		return copyRegular(source, target, name, info.Mode().Perm())
	})
}

func copyRegular(source, target *os.Root, name string, perm fs.FileMode) error {
	input, err := source.Open(name)
	if err != nil {
		return err
	}
	defer func() { _ = input.Close() }()
	output, err := target.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(output, input)
	// Preserve the checked-out mode on the new file descriptor, including executable bits.
	return errors.Join(err, output.Chmod(perm), output.Close())
}

type fileState struct {
	Mode   fs.FileMode
	Digest string
	Link   string
}

func (f fileState) describe() string {
	if f.Mode&os.ModeSymlink != 0 {
		return fmt.Sprintf("symlink -> %q", f.Link)
	}
	if f.Digest == "" {
		return "absent"
	}
	return fmt.Sprintf("regular %04o sha256:%s", f.Mode.Perm(), f.Digest)
}

type tree map[string]fileState

func snapshot(ctx context.Context, dir string) (tree, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	files := make(tree)
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		info, err := root.Lstat(name)
		if err != nil {
			return err
		}
		state := fileState{Mode: info.Mode().Type() | info.Mode().Perm()}
		switch {
		case state.Mode&os.ModeSymlink != 0:
			state.Link, err = root.Readlink(name)
		case state.Mode.IsRegular():
			file, openErr := root.Open(name)
			if openErr != nil {
				return openErr
			}
			defer func() { _ = file.Close() }()
			hash := sha256.New()
			_, err = io.Copy(hash, file)
			state.Digest = fmt.Sprintf("%x", hash.Sum(nil))
		default:
			return fmt.Errorf("unsupported file %s", name)
		}
		files[name] = state
		return err
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

type Changes struct {
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
	Changed []string `json:"changed"`
}

func compare(before, after tree) Changes {
	diff := Changes{Added: []string{}, Removed: []string{}, Changed: []string{}}
	for path, state := range after {
		if old, exists := before[path]; !exists {
			diff.Added = append(diff.Added, path)
		} else if state != old {
			diff.Changed = append(diff.Changed, path)
		}
	}
	for path := range before {
		if _, exists := after[path]; !exists {
			diff.Removed = append(diff.Removed, path)
		}
	}
	slices.Sort(diff.Added)
	slices.Sort(diff.Removed)
	slices.Sort(diff.Changed)
	return diff
}

func (diff Changes) paths() []string {
	paths := slices.Concat(diff.Added, diff.Removed, diff.Changed)
	slices.Sort(paths)
	return paths
}
