package files

import (
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/whaaaley/canon/src/engine/path"
)

type ignorePattern struct {
	tmpl    *path.Template
	re      *regexp.Regexp
	skipDir bool
}

func (g ignorePattern) matches(p string) bool {
	if g.tmpl != nil {
		return g.tmpl.Matches(p)
	}
	return g.re.MatchString(p)
}

func List(root string, ignore []string) ([]string, error) {
	ignored := make([]ignorePattern, 0, len(ignore))
	for _, glob := range ignore {
		skipDir := glob == "**" || strings.HasSuffix(glob, "/**")
		if tmpl, err := path.Parse(glob); err == nil {
			ignored = append(ignored, ignorePattern{tmpl: tmpl, skipDir: skipDir})
			continue
		}
		ignored = append(ignored, ignorePattern{re: path.Compile(glob), skipDir: skipDir})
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
