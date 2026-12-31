package testtree

import (
	"os"
	"path/filepath"
)

func write(full, content string) error {
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	return os.WriteFile(full, []byte(content), 0o644)
}

func symlink(target, link string) error {
	return os.Symlink(target, link)
}
