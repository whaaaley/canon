package files

import (
	"fmt"
	"io/fs"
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
	err = filepath.WalkDir(root, func(full string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if full == root {
			return nil
		}
		isDir := entry.IsDir()
		if !isDir && !entry.Type().IsRegular() {
			return nil
		}
		relative, err := filepath.Rel(root, full)
		if err != nil {
			return err
		}
		p := filepath.ToSlash(relative)
		if git != nil && git.Ignored(p, isDir) {
			if isDir {
				return filepath.SkipDir
			}
			return nil
		}
		for _, glob := range ignored {
			if isDir {
				if glob.skipDir && glob.matches(p) {
					return filepath.SkipDir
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
		paths = append(paths, strings.Clone(p))
		return nil
	})
	return paths, err
}
