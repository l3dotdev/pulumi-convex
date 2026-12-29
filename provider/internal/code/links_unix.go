//go:build !windows

package code

import "os"

func createDirectoryLink(target, link string) error { return os.Symlink(target, link) }

func protectStagingDirectory(path string) error { return os.Chmod(path, 0o700) }
