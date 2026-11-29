//go:build linux && amd64

package platform

import "golang.org/x/sys/unix"

// packsCode says that small code segments are packed here. See codepack.go.
const packsCode = true

// mapCodeSlab maps size bytes of new memory twice: rx to run code from and w to write it to.
//
// It fails where the kernel has no memfd, where a policy refuses to make one or to map one executable
// (vm.memfd_noexec, a seccomp or an AppArmor profile), and when memory is short.
func mapCodeSlab(size int) (rx, w []byte, err error) {
	// MFD_EXEC says what was the default before Linux 6.3, which does not know the flag.
	fd, err := unix.MemfdCreate("wazy-code", unix.MFD_CLOEXEC|unix.MFD_EXEC)
	if err == unix.EINVAL {
		fd, err = unix.MemfdCreate("wazy-code", unix.MFD_CLOEXEC)
	}
	if err != nil {
		return nil, nil, err
	}
	// The mappings keep the memory.
	defer unix.Close(fd)
	if err = unix.Ftruncate(fd, int64(size)); err != nil {
		return nil, nil, err
	}
	if w, err = unix.Mmap(fd, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED); err != nil {
		return nil, nil, err
	}
	if rx, err = unix.Mmap(fd, 0, size, unix.PROT_READ|unix.PROT_EXEC, unix.MAP_SHARED); err != nil {
		_ = unix.Munmap(w)
		return nil, nil, err
	}
	return rx, w, nil
}

func unmapCodeSlab(rx, w []byte) {
	_ = unix.Munmap(rx)
	_ = unix.Munmap(w)
}
