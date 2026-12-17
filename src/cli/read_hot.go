package cli

import (
	"errors"
	"slices"
	"strings"
)

var (
	errNotRegular = errors.New("not a regular file")
	errTooLarge   = errors.New("larger than the file limit")
)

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
	want := int(min(size, fileLimit)) + 1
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
		m, err := readHandle(h, buf[n:min(len(buf), fileLimit+1)])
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
