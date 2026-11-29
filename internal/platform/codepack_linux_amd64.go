//go:build linux && amd64

package platform

import (
	"errors"
	"sync"
	"unsafe"

	"golang.org/x/sys/unix"
)

// packsCode says that small code segments are packed here. See codepack.go.
const packsCode = true

// packedCodeFileSize is the size of the file all regions are mapped from, and so the most packed code
// a process has. A part of the file that no region was mapped from takes no memory.
const packedCodeFileSize = 16 << 30

// codeFile is the memfd that every region is a part of.
//
// It is made with the first region and kept. A file for each region would need memfd_create and
// ftruncate again whenever the code outgrows the regions it has, and a process that makes its engine
// and then gives up the system calls it no longer needs (a seccomp filter) is not allowed those:
// with one file, a new region is two calls of mmap and a released one is madvise and munmap, which
// such a process keeps for its memory anyway.
var codeFile struct {
	mu sync.Mutex
	// made says that the file was asked for, fd is it and size its size, or err is why there is none.
	made bool
	fd   int
	size int64
	err  error
	// end is where the regions mapped so far end in the file, free is where in it regions were that
	// are released, and at is where each mapped region is, by the address it runs at.
	end  int64
	free []int64
	at   map[uintptr]int64
}

// openCodeFile makes the file. It fails where the kernel has no memfd and where a policy refuses to
// make one (a seccomp filter that answers with an error, an AppArmor profile).
func openCodeFile() (fd int, size int64, err error) {
	// A file may not grow over RLIMIT_FSIZE, and asking for more is answered with SIGXFSZ too.
	size = packedCodeSlabSize
	var limit unix.Rlimit
	if err = unix.Getrlimit(unix.RLIMIT_FSIZE, &limit); err == nil {
		size = packedCodeFileSize
		if limit.Cur < uint64(size) {
			size = int64(limit.Cur)
		}
	}
	if size < packedCodeSlabSize {
		return 0, 0, errors.New("RLIMIT_FSIZE is under the size of a region of packed code")
	}
	// MFD_EXEC says what was the default before Linux 6.3, which does not know the flag.
	fd, err = unix.MemfdCreate("wazy-code", unix.MFD_CLOEXEC|unix.MFD_EXEC)
	if err == unix.EINVAL {
		fd, err = unix.MemfdCreate("wazy-code", unix.MFD_CLOEXEC)
	}
	if err != nil {
		return 0, 0, err
	}
	if err = unix.Ftruncate(fd, size); err != nil {
		_ = unix.Close(fd)
		return 0, 0, err
	}
	return fd, size, nil
}

// mapCodeSlab maps size bytes of memory that holds zeroes twice: rx to run code from and w to write
// it to. size is at most packedCodeSlabSize.
//
// It fails where there is no file to map (see openCodeFile), where a policy refuses to map one
// executable (vm.memfd_noexec, an AppArmor profile), when the file is used up, and when memory or
// address space is short.
func mapCodeSlab(size int) (rx, w []byte, err error) {
	if size <= 0 || size > packedCodeSlabSize {
		return nil, nil, errors.New("BUG: not the size of a region of packed code")
	}
	f := &codeFile
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.made {
		f.made, f.at = true, map[uintptr]int64{}
		f.fd, f.size, f.err = openCodeFile()
	}
	if f.err != nil {
		return nil, nil, f.err
	}
	var off int64
	reused := len(f.free) > 0
	switch {
	case reused:
		off = f.free[len(f.free)-1]
	case f.end+packedCodeSlabSize <= f.size:
		off = f.end
	default:
		return nil, nil, errors.New("the file of packed code is used up")
	}
	if w, err = unix.Mmap(f.fd, off, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED); err != nil {
		return nil, nil, err
	}
	if rx, err = unix.Mmap(f.fd, off, size, unix.PROT_READ|unix.PROT_EXEC, unix.MAP_SHARED); err != nil {
		_ = unix.Munmap(w)
		return nil, nil, err
	}
	if reused {
		f.free = f.free[:len(f.free)-1]
	} else {
		f.end += packedCodeSlabSize
	}
	f.at[uintptr(unsafe.Pointer(unsafe.SliceData(rx)))] = off
	return rx, w, nil
}

// unmapCodeSlab releases a region that mapCodeSlab returned: its memory goes back to the system and
// its place in the file to the next region. When the memory cannot be given back the region stays
// mapped, and the caller keeps it.
func unmapCodeSlab(rx, w []byte) error {
	f := &codeFile
	f.mu.Lock()
	defer f.mu.Unlock()
	addr := uintptr(unsafe.Pointer(unsafe.SliceData(rx)))
	off, ok := f.at[addr]
	if !ok {
		return errors.New("BUG: not a mapped region of packed code")
	}
	// Unmapping alone leaves the pages in the file. MADV_REMOVE takes them out of it, through the
	// mapping, so that it needs no system call on the file.
	if err := unix.Madvise(w, unix.MADV_REMOVE); err != nil {
		return err
	}
	delete(f.at, addr)
	f.free = append(f.free, off)
	_ = unix.Munmap(rx)
	_ = unix.Munmap(w)
	return nil
}
