//go:build unix

package cli

import "golang.org/x/sys/unix"

type fileHandle = int

const noHandle fileHandle = -1

const openFlags = unix.O_RDONLY | unix.O_NOFOLLOW | unix.O_CLOEXEC | unix.O_NONBLOCK

func openRootDir(dir string) (fileHandle, error) {
	return unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
}

func openDirAt(parent fileHandle, name string) (fileHandle, error) {
	return unix.Openat(parent, name, openFlags|unix.O_DIRECTORY, 0)
}

func openFileAt(parent fileHandle, name string) (fileHandle, error) {
	return unix.Openat(parent, name, openFlags, 0)
}

func fileInfo(h fileHandle) (int64, bool, error) {
	var stat unix.Stat_t
	if err := unix.Fstat(h, &stat); err != nil {
		return 0, false, err
	}
	return stat.Size, uint32(stat.Mode)&unix.S_IFMT == unix.S_IFREG, nil
}

func readHandle(h fileHandle, buf []byte) (int, error) {
	for {
		n, err := unix.Read(h, buf)
		if err != unix.EINTR {
			return n, err
		}
	}
}

func closeHandle(h fileHandle) {
	unix.Close(h)
}
