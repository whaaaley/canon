package files

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/whaaaley/canon/src/engine/path"
)

type ignorePattern struct {
	matches func(string) bool
	skipDir bool
}

func List(root string, ignore []string, git *GitIgnore) ([]string, error) {
	ignored := make([]ignorePattern, 0, len(ignore))
	for _, glob := range ignore {
		skipDir := glob == "**" || strings.HasSuffix(glob, "/**")
		tmpl, err := path.Parse(glob)
		if err != nil {
			return nil, fmt.Errorf("ignore: %w", err)
		}
		ignored = append(ignored, ignorePattern{tmpl.Matches, skipDir})
	}
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	var paths []string
	err = fs.WalkDir(os.DirFS(root), ".", func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fullPath(root, err)
		}
		if p == "." {
			return nil
		}
		isDir := entry.IsDir()
		if !isDir && !entry.Type().IsRegular() {
			return nil
		}
		if git != nil && git.Ignored(p, isDir) {
			if isDir {
				return fs.SkipDir
			}
			return nil
		}
		for _, glob := range ignored {
			if isDir {
				if glob.skipDir && glob.matches(p) {
					return fs.SkipDir
				}
				continue
			}
			if glob.matches(p) {
				return nil
			}
		}
		if isDir {
			return nil
		}
		paths = append(paths, p)
		return nil
	})
	return paths, err
}

func fullPath(root string, err error) error {
	var at *fs.PathError
	if errors.As(err, &at) {
		return &fs.PathError{Op: at.Op, Path: filepath.Join(root, at.Path), Err: at.Err}
	}
	return err
}
