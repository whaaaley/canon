package files

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	gopath "path"
	"path/filepath"
	"strings"

	"github.com/whaaaley/canon/src/engine/path"
)

type ignorePattern struct {
	matches func(string) bool
	skipDir bool
}

func List(root string, ignore []string, git *GitIgnore) (paths, links []string, err error) {
	ignored := make([]ignorePattern, 0, len(ignore))
	for _, glob := range ignore {
		skipDir := glob == "**" || strings.HasSuffix(glob, "/**")
		tmpl, err := path.Parse(glob)
		if err != nil {
			return nil, nil, fmt.Errorf("ignore: %w", err)
		}
		ignored = append(ignored, ignorePattern{tmpl.Matches, skipDir})
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, nil, err
	}
	err = filepath.WalkDir(root, func(full string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if full == root {
			return nil
		}
		isDir := entry.IsDir()
		isLink := entry.Type()&fs.ModeSymlink != 0
		if !isDir && !isLink && !entry.Type().IsRegular() {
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
		if isLink {
			links = append(links, strings.Clone(p))
			return nil
		}
		paths = append(paths, strings.Clone(p))
		return nil
	})
	return paths, links, err
}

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
	enter := func(entry fs.DirEntry, rest []string) (bool, error) {
		p := gopath.Join(parent, entry.Name())
		if !entry.IsDir() || git != nil && git.Ignored(p, true) {
			return false, nil
		}
		return hasFolder(root, p, rest, git)
	}
	folder := filepath.Join(root, filepath.FromSlash(parent))
	if !strings.Contains(names[0], "*") {
		info, err := os.Lstat(filepath.Join(folder, names[0]))
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return enter(fs.FileInfoToDirEntry(info), names[1:])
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
	entries, err := os.ReadDir(folder)
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if !pattern.Matches(entry.Name()) {
			continue
		}
		found, err := enter(entry, rest)
		if found {
			return true, nil
		}
		unread = cmp.Or(unread, err)
	}
	return false, unread
}
