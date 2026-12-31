package files

import (
	"cmp"
	"io/fs"
	gopath "path"
	"path/filepath"
	"strings"

	"github.com/whaaaley/canon/src/engine/path"
)

func HasFolder(root, pattern string, git *GitIgnore) (bool, error) {
	if !fs.ValidPath(pattern) {
		return false, nil
	}
	return hasFolder(root, "", strings.Split(pattern, "/"), git)
}

func hasFolder(root, parent string, names []string, git *GitIgnore) (bool, error) {
	if len(names) == 0 {
		return true, nil
	}
	enter := func(name string, rest []string) (bool, error) {
		p := gopath.Join(parent, name)
		if git != nil && git.Ignored(p, true) {
			return false, nil
		}
		return hasFolder(root, p, rest, git)
	}
	folder := filepath.Join(root, filepath.FromSlash(parent))
	if !strings.Contains(names[0], "*") {
		found, err := isFolder(filepath.Join(folder, names[0]))
		if err != nil || !found {
			return false, err
		}
		return enter(names[0], names[1:])
	}
	var unread error
	rest := names[1:]
	if names[0] == "**" {
		found, err := hasFolder(root, parent, rest, git)
		if found {
			return true, nil
		}
		unread, rest = err, names
	}
	pattern, err := path.Parse(names[0])
	if err != nil {
		return false, err
	}
	folders, err := foldersIn(folder)
	if err != nil {
		return false, err
	}
	for _, name := range folders {
		if !pattern.Matches(name) {
			continue
		}
		found, err := enter(name, rest)
		if found {
			return true, nil
		}
		unread = cmp.Or(unread, err)
	}
	return false, unread
}
