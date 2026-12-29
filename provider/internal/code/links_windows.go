//go:build windows

package code

import (
	"encoding/binary"
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

// Junctions preserve pnpm directory routing without privileged symlink
// creation or invoking a shell. Only a new staging-owned directory is modified.
func createDirectoryLink(target, link string) error {
	if err := os.Mkdir(link, 0o700); err != nil {
		return err
	}
	success := false
	defer func() {
		if !success {
			_ = os.Remove(link)
		}
	}()
	name, err := windows.UTF16PtrFromString(link)
	if err != nil {
		return err
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	substitute := `\??\` + target
	if strings.HasPrefix(target, `\\`) {
		substitute = `\??\UNC\` + strings.TrimPrefix(target, `\\`)
	}
	sub, err := windows.UTF16FromString(substitute)
	if err != nil {
		return err
	}
	printName, err := windows.UTF16FromString(target)
	if err != nil {
		return err
	}
	dataLength := 8 + 2*(len(sub)+len(printName))
	data := make([]byte, 8+dataLength)
	binary.LittleEndian.PutUint32(data[0:4], windows.IO_REPARSE_TAG_MOUNT_POINT)
	binary.LittleEndian.PutUint16(data[4:6], uint16(dataLength))
	binary.LittleEndian.PutUint16(data[10:12], uint16((len(sub)-1)*2))
	binary.LittleEndian.PutUint16(data[12:14], uint16(len(sub)*2))
	binary.LittleEndian.PutUint16(data[14:16], uint16((len(printName)-1)*2))
	cursor := 16
	for _, chars := range [][]uint16{sub, printName} {
		for _, char := range chars {
			binary.LittleEndian.PutUint16(data[cursor:cursor+2], char)
			cursor += 2
		}
	}
	var returned uint32
	err = windows.DeviceIoControl(handle, windows.FSCTL_SET_REPARSE_POINT, &data[0], uint32(len(data)), nil, 0, &returned, nil)
	if err == nil {
		success = true
	}
	return err
}

func protectStagingDirectory(path string) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	descriptor, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		return err
	}
	dacl, _, err := descriptor.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}
