package files

import (
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/whaaaley/canon/src/engine/path"
)

type ignorePattern struct {
	matches func(string) bool
	skipDir bool
}

func List(root string, ignore []string) ([]string, error) {
	ignored := make([]ignorePattern, 0, len(ignore))
	for _, glob := range ignore {
		skipDir := glob == "**" || strings.HasSuffix(glob, "/**")
		// A glob that parses as a template keeps its fast matchers, and any other is matched as a plain glob.
		var matches func(string) bool
		if tmpl, err := path.Parse(glob); err == nil {
			matches = tmpl.Matches
		} else {
			matches = path.Compile(glob).MatchString
		}
		ignored = append(ignored, ignorePattern{matches, skipDir})
	}
	var paths []string
	err := filepath.WalkDir(root, func(full string, entry fs.DirEntry, err error) error {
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
		paths = append(paths, p)
		return nil
	})
	return paths, err
}
