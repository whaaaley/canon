package files

import (
	"io/fs"
	"path/filepath"
	"regexp"

	"github.com/whaaaley/decide/src/engine/path"
)

func List(root string, ignore []string) ([]string, error) {
	ignored := make([]*regexp.Regexp, 0, len(ignore))
	for _, glob := range ignore {
		ignored = append(ignored, path.Compile(glob))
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
