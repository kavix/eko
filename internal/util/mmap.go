package util

import (
	"os"
)

type File struct {
	Data   []byte
	handle uintptr
}

func Open(path string, writeable bool) (*File, error) {
	flag := os.O_RDONLY
	if writeable {
		flag = os.O_RDWR
	}
	f, err := os.OpenFile(path, flag, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, err
	}

	size := int(info.Size())
	if size == 0 {
		// mmap does not support zero-length mappings.
		return &File{Data: nil}, nil
	}

	return openFile(f.Fd(), size, writeable)
}

func (f *File) Close() error {
	return f.closeFile()
}
