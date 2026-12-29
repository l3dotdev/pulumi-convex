//go:build !windows

package code

import (
	"os"
	"path/filepath"
)

func realPath(path string) (string, error) { return filepath.EvalSymlinks(path) }

func isPathLink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}
