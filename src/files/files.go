package files

import (
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
)

// Reports whether a slash-separated path matches a glob, where * stays within one segment and ** crosses any number.
func Match(glob, path string) bool {
	return pattern(glob).MatchString(path)
}

func pattern(glob string) *regexp.Regexp {
	var out strings.Builder
	out.WriteString("(?s)^")
	for i := 0; i < len(glob); i++ {
		switch {
		case strings.HasPrefix(glob[i:], "**/"):
			out.WriteString("(?:.*/)?")
			i += 2
		case strings.HasPrefix(glob[i:], "**"):
			out.WriteString(".*")
			i++
		case glob[i] == '*':
			out.WriteString("[^/]*")
		case glob[i] == '?':
			out.WriteString("[^/]")
		default:
			out.WriteString(regexp.QuoteMeta(glob[i : i+1]))
		}
	}
	out.WriteString("$")
	return regexp.MustCompile(out.String())
}

// Lists every file under root as a sorted slash-separated relative path, leaving out each one an ignore glob matches.
func List(root string, ignore []string) ([]string, error) {
	ignored := make([]*regexp.Regexp, 0, len(ignore))
	for _, glob := range ignore {
		ignored = append(ignored, pattern(glob))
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
		path := filepath.ToSlash(relative)
		for _, glob := range ignored {
			if glob.MatchString(path) {
				return nil
			}
		}
		paths = append(paths, path)
		return nil
	})
	return paths, err
}
