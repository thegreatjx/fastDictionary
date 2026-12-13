//go:build unix || android

package offline

import (
	"os"
	"syscall"
)

func readFlatIndexBytes(path string) ([]byte, func() error, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	size := info.Size()
	if size <= 0 || size > int64(int(^uint(0)>>1)) {
		return nil, nil, os.ErrInvalid
	}
	data, err := syscall.Mmap(int(f.Fd()), 0, int(size), syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		raw, readErr := os.ReadFile(path)
		return raw, nil, readErr
	}
	return data, func() error { return syscall.Munmap(data) }, nil
}
