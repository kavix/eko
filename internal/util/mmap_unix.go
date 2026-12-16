//go:build unix

package util

import "golang.org/x/sys/unix"

func openFile(fd uintptr, size int, writeable bool) (*File, error) {
	prot := unix.PROT_READ
	if writeable {
		prot |= unix.PROT_WRITE
	}

	data, err := unix.Mmap(int(fd), 0, size, prot, unix.MAP_SHARED)
	if err != nil {
		return nil, err
	}

	return &File{
		Data: data,
	}, nil

}

func (f *File) closeFile() error {
	if f.Data == nil {
		return nil
	}

	err := unix.Munmap(f.Data)
	f.Data = nil
	return err
}
