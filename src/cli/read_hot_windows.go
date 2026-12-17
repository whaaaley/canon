package cli

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

type fileHandle = windows.Handle

const noHandle fileHandle = windows.InvalidHandle

var errReparsePoint = errors.New("a symlink or junction")

const (
	openAccess  = windows.SYNCHRONIZE | windows.FILE_GENERIC_READ | windows.STANDARD_RIGHTS_READ | windows.FILE_READ_ATTRIBUTES | windows.FILE_READ_EA
	openShare   = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE
	openOptions = windows.FILE_SYNCHRONOUS_IO_NONALERT | windows.FILE_OPEN_REPARSE_POINT
)

func openRootDir(dir string) (fileHandle, error) {
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return noHandle, err
	}
	return windows.CreateFile(name, windows.GENERIC_READ, openShare, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
}

func openDirAt(parent fileHandle, name string) (fileHandle, error) {
	return openAt(parent, name, openAccess|windows.FILE_LIST_DIRECTORY, openOptions|windows.FILE_DIRECTORY_FILE)
}

func openFileAt(parent fileHandle, name string) (fileHandle, error) {
	return openAt(parent, name, openAccess, openOptions|windows.FILE_NON_DIRECTORY_FILE)
}

const maxNameUnits = 255

var errNameInvalid = errors.New("a name Windows cannot open")

func ntName(name string, buf *[maxNameUnits]uint16) (windows.NTUnicodeString, error) {
	n := 0
	for _, r := range name {
		if r == 0 {
			return windows.NTUnicodeString{}, errNameInvalid
		}
		units := 1
		if r >= 0x10000 {
			units = 2
		}
		if n+units > len(buf) {
			return windows.NTUnicodeString{}, errNameInvalid
		}
		if units == 2 {
			r -= 0x10000
			buf[n] = uint16(0xd800 + r>>10)
			buf[n+1] = uint16(0xdc00 + r&0x3ff)
		} else {
			buf[n] = uint16(r)
		}
		n += units
	}
	if n == 0 {
		return windows.NTUnicodeString{}, errNameInvalid
	}
	size := uint16(n * 2)
	return windows.NTUnicodeString{Length: size, MaximumLength: size, Buffer: &buf[0]}, nil
}

func openAt(parent fileHandle, name string, access, options uint32) (fileHandle, error) {
	var units [maxNameUnits]uint16
	objectName, err := ntName(name, &units)
	if err != nil {
		return noHandle, err
	}
	attrs := windows.OBJECT_ATTRIBUTES{
		RootDirectory: parent,
		ObjectName:    &objectName,
		Attributes:    windows.OBJ_CASE_INSENSITIVE,
	}
	attrs.Length = uint32(unsafe.Sizeof(attrs))
	var h fileHandle
	var status windows.IO_STATUS_BLOCK
	if err := windows.NtCreateFile(&h, access, &attrs, &status, nil, 0, openShare, windows.FILE_OPEN, options, 0, 0); err != nil {
		if ntStatus, ok := err.(windows.NTStatus); ok {
			return noHandle, ntStatus.Errno()
		}
		return noHandle, err
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		windows.CloseHandle(h)
		return noHandle, err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		windows.CloseHandle(h)
		return noHandle, errReparsePoint
	}
	return h, nil
}

func fileInfo(h fileHandle) (int64, bool, error) {
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return 0, false, err
	}
	regular := info.FileAttributes&(windows.FILE_ATTRIBUTE_DIRECTORY|windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DEVICE) == 0
	return int64(info.FileSizeHigh)<<32 | int64(info.FileSizeLow), regular, nil
}

func readHandle(h fileHandle, buf []byte) (int, error) {
	var done uint32
	err := windows.ReadFile(h, buf, &done, nil)
	if err == windows.ERROR_HANDLE_EOF || err == windows.ERROR_BROKEN_PIPE {
		return 0, nil
	}
	return int(done), err
}

func closeHandle(h fileHandle) {
	windows.CloseHandle(h)
}
