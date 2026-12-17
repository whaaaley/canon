package cli

import (
	"errors"
	"slices"
	"strings"
	"syscall"
)

var (
	errNotRegular = errors.New("not a regular file")
	errTooLarge   = errors.New("larger than the file limit")
)

const openFlags = syscall.O_RDONLY | syscall.O_NOFOLLOW | syscall.O_CLOEXEC | syscall.O_NONBLOCK

// governedReader reads regular files below root without following symlinks, once per governed file.
// It keeps the last folder it opened, so files listed together in one folder open that folder once.
// The returned bytes are valid until the next read.
type governedReader struct {
	root   int
	dir    string
	dirFD  int
	buffer []byte
}

func newGovernedReader(root int) *governedReader {
	return &governedReader{root: root, dirFD: -1}
}

func (r *governedReader) close() {
	if r.dirFD >= 0 {
		syscall.Close(r.dirFD)
		r.dirFD = -1
		r.dir = ""
	}
}

func (r *governedReader) read(path string) ([]byte, error) {
	parent, name := r.root, path
	if slash := strings.LastIndexByte(path, '/'); slash >= 0 {
		dir := path[:slash]
		name = path[slash+1:]
		if r.dirFD < 0 || dir != r.dir {
			fd, err := openDirNoFollowAt(r.root, dir)
			if err != nil {
				return nil, err
			}
			r.close()
			r.dir, r.dirFD = dir, fd
		}
		parent = r.dirFD
	}
	fd, err := syscall.Openat(parent, name, openFlags, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.Close(fd)
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil {
		return nil, err
	}
	if stat.Mode&syscall.S_IFMT != syscall.S_IFREG {
		return nil, errNotRegular
	}
	// Read one byte past the limit, so a file that grew past it since Fstat is still refused.
	want := int(min(stat.Size, fileLimit)) + 1
	if cap(r.buffer) < want {
		r.buffer = slices.Grow(r.buffer[:0], want)
	}
	buf := r.buffer[:cap(r.buffer)]
	n := 0
	for n <= fileLimit {
		if n == len(buf) {
			r.buffer = slices.Grow(buf, len(buf))
			buf = r.buffer[:cap(r.buffer)]
		}
		m, err := syscall.Read(fd, buf[n:min(len(buf), fileLimit+1)])
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return nil, err
		}
		if m == 0 {
			break
		}
		n += m
	}
	if n > fileLimit {
		return nil, errTooLarge
	}
	return buf[:n], nil
}

// Opens each folder of dir with O_NOFOLLOW from the one before, so no symlink anywhere in dir is followed.
func openDirNoFollowAt(root int, dir string) (int, error) {
	parent, owned := root, false
	rest := dir
	for {
		part, next, more := strings.Cut(rest, "/")
		fd, err := syscall.Openat(parent, part, openFlags|syscall.O_DIRECTORY, 0)
		if owned {
			syscall.Close(parent)
		}
		if err != nil {
			return -1, err
		}
		if !more {
			return fd, nil
		}
		parent, owned, rest = fd, true, next
	}
}
