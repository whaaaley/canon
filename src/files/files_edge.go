package files

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

func List(root string, ignore []string, git *GitIgnore) (paths, links []string, err error) {
	found, err := newWalk(ignore, git)
	if err != nil {
		return nil, nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, nil, err
	}
	err = filepath.WalkDir(root, func(full string, entry fs.DirEntry, err error) error {
		if err != nil || full == root {
			return err
		}
		relative, err := filepath.Rel(root, full)
		if err != nil {
			return err
		}
		p := filepath.ToSlash(relative)
		if !entry.IsDir() {
			found.add(p, entry.Type())
			return nil
		}
		if !found.enters(p) {
			return filepath.SkipDir
		}
		return nil
	})
	return found.paths, found.links, err
}

func isFolder(full string) (bool, error) {
	info, err := os.Lstat(full)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return info.IsDir(), nil
}

func foldersIn(full string) ([]string, error) {
	entries, err := os.ReadDir(full)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}
