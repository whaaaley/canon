package files

import (
	"io/fs"
	"path/filepath"
	"regexp"

	"github.com/whaaaley/decide/src/engine/path"
)

// Compile compiles a glob into a pattern a slash-separated path matches, where * stays within one segment and ** crosses any number.
func Compile(glob string) *regexp.Regexp {
	return path.Compile(glob)
}

// Governs reports whether any path is matched by a pattern without a leading ! and by none with one.
func Governs(patterns, paths []string) bool {
	return path.Governs(patterns, paths)
}

// List lists every file under root as a sorted slash-separated relative path, leaving out each one an ignore glob matches.
func List(root string, ignore []string) ([]string, error) {
	ignored := make([]*regexp.Regexp, 0, len(ignore))
	for _, glob := range ignore {
		ignored = append(ignored, Compile(glob))
	}
	var paths []string
	err := filepath.WalkDir(root, func(full string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		relative, err := filepath.Rel(root, full)
		if err != nil {
			return err
		}
		p := filepath.ToSlash(relative)
		for _, glob := range ignored {
			if glob.MatchString(p) {
				return nil
			}
		}
		paths = append(paths, p)
		return nil
	})
	return paths, err
}
