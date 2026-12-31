package rules

import (
	"io/fs"
	"os"
)

type entry struct {
	name   string
	folder bool
}

func lookAt(full string) (exists, folder bool) {
	info, err := os.Stat(full)
	return err == nil, err == nil && info.IsDir()
}

func readFile(full string) ([]byte, error) {
	return os.ReadFile(full)
}

func listFolder(full string) ([]entry, error) {
	found, err := os.ReadDir(full)
	if err != nil {
		return nil, err
	}
	entries := make([]entry, len(found))
	for i, e := range found {
		entries[i] = entry{e.Name(), e.IsDir()}
	}
	return entries, nil
}

type project struct{ root *os.Root }

func openProject(dir string) (project, error) {
	root, err := os.OpenRoot(dir)
	return project{root}, err
}

func (p project) close() {
	p.root.Close()
}

func (p project) read(name string) ([]byte, error) {
	return p.root.ReadFile(name)
}

func (p project) isLink(name string) bool {
	info, err := p.root.Lstat(name)
	return err == nil && info.Mode()&fs.ModeSymlink != 0
}
