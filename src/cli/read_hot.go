package cli

import (
	"errors"
	"slices"
	"strings"

	"github.com/whaaaley/canon/src/check"
)

var (
	errNotRegular = errors.New("not a regular file")
	errTooLarge   = errors.New("larger than the file limit")
)

const peekOver = 64 << 10

type governedReader struct {
	root   fileHandle
	dir    string
	dirH   fileHandle
	buffer []byte
}

func newGovernedReader(root string) (*governedReader, error) {
	h, err := openRootDir(root)
	if err != nil {
		return nil, err
	}
	return &governedReader{root: h, dirH: noHandle}, nil
}

func (r *governedReader) Close() {
	r.closeDir()
	if r.root != noHandle {
		closeHandle(r.root)
		r.root = noHandle
	}
}

func (r *governedReader) closeDir() {
	if r.dirH != noHandle {
		closeHandle(r.dirH)
		r.dirH = noHandle
		r.dir = ""
	}
}

func (r *governedReader) Read(path string) ([]byte, error) {
	return r.read(path, false)
}

func (r *governedReader) ReadText(path string) ([]byte, error) {
	return r.read(path, true)
}

func (r *governedReader) read(path string, text bool) ([]byte, error) {
	parent, name := r.root, path
	if slash := strings.LastIndexByte(path, '/'); slash >= 0 {
		dir := path[:slash]
		name = path[slash+1:]
		if r.dirH == noHandle || dir != r.dir {
			h, err := openDirNoFollow(r.root, dir)
			if err != nil {
				return nil, err
			}
			r.closeDir()
			r.dir, r.dirH = dir, h
		}
		parent = r.dirH
	}
	h, err := openFileAt(parent, name)
	if err != nil {
		return nil, err
	}
	defer closeHandle(h)
	size, regular, err := fileInfo(h)
	if err != nil {
		return nil, err
	}
	if !regular {
		return nil, errNotRegular
	}
	r.buffer = r.buffer[:0]
	if text && size > peekOver {
		if err := r.fill(h, check.BinaryPrefix, check.BinaryPrefix); err != nil {
			return nil, err
		}
		if check.Binary(r.buffer) {
			return r.buffer, nil
		}
	}
	if err := r.fill(h, int(min(size, fileLimit))+1, fileLimit+1); err != nil {
		return nil, err
	}
	if len(r.buffer) > fileLimit {
		return nil, errTooLarge
	}
	return r.buffer, nil
}

func (r *governedReader) fill(h fileHandle, want, limit int) error {
	buf := r.buffer
	for len(buf) < limit {
		if cap(buf) < want {
			buf = slices.Grow(buf, want-len(buf))
		}
		m, err := readHandle(h, buf[len(buf):min(cap(buf), limit)])
		if err != nil {
			return err
		}
		if m == 0 {
			break
		}
		buf = buf[:len(buf)+m]
		if len(buf) == cap(buf) {
			want = 2 * len(buf)
		}
	}
	r.buffer = buf
	return nil
}

func openDirNoFollow(root fileHandle, dir string) (fileHandle, error) {
	parent, owned := root, false
	rest := dir
	for {
		part, next, more := strings.Cut(rest, "/")
		h, err := openDirAt(parent, part)
		if owned {
			closeHandle(parent)
		}
		if err != nil {
			return noHandle, err
		}
		if !more {
			return h, nil
		}
		parent, owned, rest = h, true, next
	}
}
