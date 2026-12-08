//go:build linux

package overlay

import "golang.org/x/sys/unix"

func memfdCreate() (int, error) {
	return unix.MemfdCreate("hints-shm", unix.MFD_CLOEXEC)
}

func ftruncate(fd int, size int64) error { return unix.Ftruncate(fd, size) }

func closeFd(fd int) {
	if fd >= 0 {
		_ = unix.Close(fd)
	}
}

func mmapRW(fd, size int) ([]byte, error) {
	return unix.Mmap(fd, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
}

func munmap(b []byte) { _ = unix.Munmap(b) }

func mmapRO(fd, size int) ([]byte, error) {
	return unix.Mmap(fd, 0, size, unix.PROT_READ, unix.MAP_PRIVATE)
}
