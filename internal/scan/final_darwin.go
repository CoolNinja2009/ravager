//go:build darwin

package scan

import (
	"bytes"
	"errors"
	"os"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/unix"
)

// pathBufs holds the buffers of F_GETPATH. A buffer of the pool is on the heap, so the kernel writes to memory
// that does not move during the call.
var pathBufs = sync.Pool{New: func() any { b := make([]byte, unix.PathMax); return &b }}

// FinalPath opens a path without following a link as the last part (O_EVTONLY | O_NOFOLLOW: the open is for
// events only and reads no data) and asks macOS for the path of the descriptor with fcntl(F_GETPATH). The
// clean compares the key of the result with the key of the path: a difference means a link in a folder above,
// or a changed path.
//
// golang.org/x/sys/unix has no fcntl call with a buffer for F_GETPATH. FcntlInt gives the address of the
// buffer as the third argument, which is the same value that the C call gets (the buffer stays alive with
// runtime.KeepAlive).
func FinalPath(path string) (string, error) {
	fd, err := unix.Open(path, unix.O_EVTONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return "", &os.PathError{Op: "open", Path: path, Err: err}
	}
	defer unix.Close(fd)
	bp := pathBufs.Get().(*[]byte)
	defer pathBufs.Put(bp)
	buf := *bp
	clear(buf)
	_, err = unix.FcntlInt(uintptr(fd), unix.F_GETPATH, int(uintptr(unsafe.Pointer(&buf[0]))))
	runtime.KeepAlive(buf)
	if err != nil {
		return "", &os.PathError{Op: "fcntl F_GETPATH", Path: path, Err: err}
	}
	n := bytes.IndexByte(buf, 0)
	if n <= 0 {
		return "", errors.New("F_GETPATH gave no path")
	}
	return string(buf[:n]), nil
}
