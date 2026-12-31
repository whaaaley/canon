package files

import (
	"fmt"
	"io/fs"
	"strings"

	"github.com/whaaaley/canon/src/engine/path"
)

type ignorePattern struct {
	matches func(string) bool
	skipDir bool
}

type walk struct {
	ignored      []ignorePattern
	git          *GitIgnore
	paths, links []string
}

func newWalk(ignore []string, git *GitIgnore) (*walk, error) {
	ignored := make([]ignorePattern, 0, len(ignore))
	for _, glob := range ignore {
		skipDir := glob == "**" || strings.HasSuffix(glob, "/**")
		tmpl, err := path.Parse(glob)
		if err != nil {
			return nil, fmt.Errorf("ignore: %w", err)
		}
		ignored = append(ignored, ignorePattern{tmpl.Matches, skipDir})
	}
	return &walk{ignored: ignored, git: git}, nil
}

func (w *walk) enters(folder string) bool {
	if w.git != nil && w.git.Ignored(folder, true) {
		return false
	}
	for _, glob := range w.ignored {
		if glob.skipDir && glob.matches(folder) {
			return false
		}
	}
	return true
}

func (w *walk) add(p string, kind fs.FileMode) {
	isLink := kind&fs.ModeSymlink != 0
	if !isLink && !kind.IsRegular() || w.git != nil && w.git.Ignored(p, false) {
		return
	}
	for _, glob := range w.ignored {
		if glob.matches(p) {
			return
		}
	}
	if isLink {
		w.links = append(w.links, strings.Clone(p))
		return
	}
	w.paths = append(w.paths, strings.Clone(p))
}
