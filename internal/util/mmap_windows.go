package util

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

func openFile(fd uintptr, size int, writeable bool) (*File, error) {
	protect := uint32(windows.PAGE_READONLY)
	access := uint32(windows.FILE_MAP_READ)
	if writeable {
		protect = windows.PAGE_READWRITE
		access = windows.FILE_MAP_WRITE
	}

	h, err := windows.CreateFileMapping(windows.Handle(fd), nil, protect, 0, uint32(size), nil)
	if err != nil {
		return nil, err
	}
	// The mapping handle can be closed after the view is created;
	// the view keeps its own reference.
	defer windows.CloseHandle(h)

	addr, err := windows.MapViewOfFile(h, access, 0, 0, uintptr(size))
	if err != nil {
		return nil, err
	}

	ptr := *(*unsafe.Pointer)(unsafe.Pointer(&addr))
	data := unsafe.Slice((*byte)(ptr), size)

	return &File{Data: data}, nil
}

func (f *File) closeFile() error {
	if f.Data == nil {
		return nil
	}
	addr := uintptr(unsafe.Pointer(&f.Data[0]))
	err := windows.UnmapViewOfFile(addr)
	f.Data = nil
	return err
}
