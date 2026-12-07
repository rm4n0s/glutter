//go:build linux

package filemap

import (
	"os"
	"syscall"

	"github.com/rm4n0s/errors"
)

// Mapper maps files with mmap. It implements text.FileMapper.
//
// Flutter: no counterpart
type Mapper struct{}

// MapFile maps the whole file at path, read-only and private, and returns its bytes and the function that
// unmaps them. It fails with FileMapFailed when the file cannot be opened, is empty, or cannot be mapped;
// the text engine then reads the file. The bytes are never written: a write faults. A file that is
// truncated while it is mapped makes a read past its new end fault (SIGBUS); the packages of a system
// replace font files with a new file, which leaves the mapped one as it was.
//
// Flutter: no counterpart
func (Mapper) MapFile(path string) (data []byte, unmap func(), err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, errors.NewErr(tagFileMapFailed, err).SetMetadata("path", path, "op", "open")
	}
	defer func() { _ = f.Close() }() // the mapping stays after the descriptor is closed
	fi, err := f.Stat()
	if err != nil {
		return nil, nil, errors.NewErr(tagFileMapFailed, err).SetMetadata("path", path, "op", "stat")
	}
	size := fi.Size()
	if size <= 0 || size != int64(int(size)) {
		return nil, nil, errors.New(tagFileMapFailed, "the file is empty or too large to map", "path", path, "size", size)
	}
	data, err = syscall.Mmap(int(f.Fd()), 0, int(size), syscall.PROT_READ, syscall.MAP_PRIVATE)
	if err != nil {
		return nil, nil, errors.NewErr(tagFileMapFailed, err).SetMetadata("path", path, "op", "mmap", "size", size)
	}
	return data, func() {
		// The only failure is for an address that is not a mapping, which this one is.
		_ = syscall.Munmap(data)
	}, nil
}

const tagFileMapFailed = "FileMapFailed"
