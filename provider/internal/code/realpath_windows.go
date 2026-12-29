//go:build windows

package code

import (
	"strings"

	"golang.org/x/sys/windows"
)

// EvalSymlinks does not necessarily resolve Windows mount-point junctions.
// Filesystem-handle resolution also follows pnpm junction ancestors.
func realPath(path string) (string, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	handle, err := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", err
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	buffer := make([]uint16, 512)
	for {
		size, err := windows.GetFinalPathNameByHandle(handle, &buffer[0], uint32(len(buffer)), 0)
		if err != nil {
			return "", err
		}
		if size >= uint32(len(buffer)) {
			buffer = make([]uint16, size+1)
			continue
		}
		result := windows.UTF16ToString(buffer[:size])
		if strings.HasPrefix(result, `\\?\UNC\`) {
			return `\\` + strings.TrimPrefix(result, `\\?\UNC\`), nil
		}
		return strings.TrimPrefix(result, `\\?\`), nil
	}
}

func isPathLink(path string) bool {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	attributes, err := windows.GetFileAttributes(name)
	return err == nil && attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
}
