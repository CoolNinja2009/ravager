//go:build windows

package shell

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"ravager/internal/env"
	"ravager/internal/recycle"
)

const driveFixed = 3 // winbase.h DRIVE_FIXED

// Volume reads the settings of the Recycle Bin of the volume of a path. The values come from:
//   - GetVolumePathNameW and GetDriveTypeW: the root of the volume and the type of the drive.
//   - The policies NoRecycleFiles and RecycleBinSize (percent of the volume) in
//     Software\Microsoft\Windows\CurrentVersion\Policies\Explorer of HKCU and HKLM. When more than one
//     capacity is found, the smallest one counts.
//   - NukeOnDelete and MaxCapacity (megabytes) in
//     HKCU\Software\Microsoft\Windows\CurrentVersion\Explorer\BitBucket\Volume\{GUID of the volume}. These are
//     the values of the Properties sheet of the Recycle Bin. Windows does not document them. When the key is
//     not there, the capacity is not known (0).
//   - SHQueryRecycleBinW: the size of the items that are in the bin of the volume now.
func (s *Shell) Volume(path string) (recycle.Volume, error) {
	var v recycle.Volume
	root, err := volumeRoot(path)
	if err != nil {
		return v, err
	}
	r16, _ := windows.UTF16PtrFromString(root)
	v.Fixed = windows.GetDriveType(r16) == driveFixed
	if !v.Fixed {
		return v, nil
	}
	var total uint64
	if err := windows.GetDiskFreeSpaceEx(r16, nil, &total, nil); err != nil {
		return v, fmt.Errorf("cannot read the size of %s: %w", root, err)
	}
	var src []string
	for _, k := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		h, err := registry.OpenKey(k, `Software\Microsoft\Windows\CurrentVersion\Policies\Explorer`, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		hive := map[registry.Key]string{registry.CURRENT_USER: "HKCU", registry.LOCAL_MACHINE: "HKLM"}[k]
		if n, _, err := h.GetIntegerValue("NoRecycleFiles"); err == nil && n != 0 {
			v.NoBin = true
			src = append(src, hive+" policy NoRecycleFiles")
		}
		if pc, _, err := h.GetIntegerValue("RecycleBinSize"); err == nil {
			v.Capacity = smaller(v.Capacity, int64(total/100*pc))
			src = append(src, fmt.Sprintf("%s policy RecycleBinSize=%d%%", hive, pc))
		}
		h.Close()
	}
	guid, err := volumeGUID(root)
	if err != nil {
		return v, err
	}
	h, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Explorer\BitBucket\Volume\`+guid, registry.QUERY_VALUE)
	if err == nil {
		if n, _, err := h.GetIntegerValue("NukeOnDelete"); err == nil && n != 0 {
			v.NoBin = true
			src = append(src, "HKCU BitBucket NukeOnDelete")
		}
		if mb, _, err := h.GetIntegerValue("MaxCapacity"); err == nil {
			v.Capacity = smaller(v.Capacity, int64(mb)<<20)
			src = append(src, fmt.Sprintf("HKCU BitBucket MaxCapacity=%d MB", mb))
		}
		h.Close()
	} else {
		src = append(src, "no BitBucket key for "+guid)
	}
	v.Used = binUsed(root)
	v.Source = strings.Join(src, ", ")
	return v, nil
}

// volumeRoot gives the root of the volume of a path (for example C:\, or the folder of a mount point).
func volumeRoot(path string) (string, error) {
	p16, err := windows.UTF16PtrFromString(env.Long(path))
	if err != nil {
		return "", err
	}
	buf := make([]uint16, windows.MAX_LONG_PATH)
	if err := windows.GetVolumePathName(p16, &buf[0], uint32(len(buf))); err != nil {
		return "", fmt.Errorf("cannot find the volume of %s: %w", path, err)
	}
	return env.Short(windows.UTF16ToString(buf)), nil
}

// volumeGUID gives the {GUID} of a volume root (from \\?\Volume{GUID}\).
func volumeGUID(root string) (string, error) {
	r := root
	if !strings.HasSuffix(r, `\`) {
		r += `\`
	}
	r16, _ := windows.UTF16PtrFromString(r)
	buf := make([]uint16, 64)
	if err := windows.GetVolumeNameForVolumeMountPoint(r16, &buf[0], uint32(len(buf))); err != nil {
		return "", fmt.Errorf("cannot find the volume name of %s: %w", root, err)
	}
	name := windows.UTF16ToString(buf)
	i, k := strings.Index(name, "{"), strings.Index(name, "}")
	if i < 0 || k < i {
		return "", fmt.Errorf("unexpected volume name %q", name)
	}
	return name[i : k+1], nil
}

// shQueryRBInfo is SHQUERYRBINFO of shellapi.h. On 64-bit Windows the structure has natural alignment
// (shellapi.h uses pshpack1.h only when _WIN64 is not defined).
type shQueryRBInfo struct {
	cbSize   uint32
	size     int64
	numItems int64
}

// binUsed gives the size of the items in the bin of a volume, or -1.
func binUsed(root string) int64 {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		return -1 // the layout above is only right for 64-bit Windows
	}
	info := &shQueryRBInfo{}
	info.cbSize = uint32(unsafe.Sizeof(*info))
	keep(info)
	defer drop(info)
	r16, _ := windows.UTF16PtrFromString(root)
	hr, _, _ := procSHQueryRecycleBinW.Call(uintptr(unsafe.Pointer(r16)), uintptr(unsafe.Pointer(info)))
	if failed(hr) {
		return -1
	}
	return info.size
}

// Hold is true: Windows can delete a single file permanently when it is too large for the bin, and the sink
// cannot see it before the delete (DESIGN.md section 8). The hold link restores such a file.
func (s *Shell) Hold() bool { return true }

// PathLimit gives the largest length of a relative path inside the item that the bin takes, with a margin:
// maxFullPath less the item path, less the separator, less limitMargin. A value below 0 means that the
// path of the item itself is too long.
func (s *Shell) PathLimit(path string) int {
	return pathLimit(path)
}

// operation holds the out values of the COM calls. It is on the heap (see keep), so its memory does not move
// while Windows writes to it.
type operation struct {
	fo      *comObj
	item    *comObj
	cookie  uint32
	aborted int32
	sink    *sinkObj
}

// Result tells what happened in one move. Tests and the experiments of DESIGN.md section 12 read it.
type Result struct {
	HR      uint32 // the HRESULT of PerformOperations
	Aborted bool   // GetAnyOperationsAborted
	Refused bool   // the sink refused a permanent delete
	// Unexpected is true when the sink refused an announcement for another item, or an operation that is
	// not a delete.
	Unexpected bool
	Pre        []string
	Post       []string
	Other      []string
	BinPath    string
	PostSeen   bool // PostDeleteItem came for the item
	PostHR     uint32
}

// Move moves one item to the Recycle Bin with IFileOperation.
func (s *Shell) Move(path string) (recycle.Receipt, error) {
	res, err := s.move(path)
	if err != nil {
		return recycle.Receipt{}, err
	}
	switch {
	case res.Unexpected:
		return recycle.Receipt{}, recycle.Keep(recycle.WhyUnexpected,
			fmt.Errorf("Windows announced an operation that Ravager did not expect (%s), and Ravager stopped it",
				strings.Join(append(append([]string{}, res.Other...), res.Pre...), "; ")))
	case res.Refused:
		return recycle.Receipt{}, recycle.Keep(recycle.WhyPermanent,
			errors.New("Windows was about to delete the item permanently, and Ravager stopped it"))
	case res.PostSeen && failed(uintptr(res.PostHR)):
		return recycle.Receipt{}, recycle.Keep(whyOfHR(res.PostHR), hrErr("the delete", res.PostHR))
	case failed(uintptr(res.HR)):
		return recycle.Receipt{}, recycle.Keep(whyOfHR(res.HR), hrErr("PerformOperations", res.HR))
	case res.Aborted:
		return recycle.Receipt{}, recycle.Keep(recycle.WhyMoveFailed, errors.New("Windows stopped the operation"))
	case res.PostSeen && res.BinPath == "":
		// PostDeleteItem: psiNewlyCreated is NULL when the item was fully deleted.
		return recycle.Receipt{}, recycle.Fatal(recycle.WhyAfterCheck,
			errors.New("Windows reports that it deleted the item permanently"))
	}
	return recycle.Receipt{BinPath: res.BinPath}, nil
}

// move runs the operation on a new thread of the system that is locked for COM (a single-threaded
// apartment). The thread ends with the goroutine, because the goroutine does not unlock it.
func (s *Shell) move(path string) (Result, error) {
	type answer struct {
		r   Result
		err error
	}
	ch := make(chan answer, 1)
	go func() {
		runtime.LockOSThread()
		r, err := moveOnThread(path)
		ch <- answer{r, err}
	}()
	a := <-ch
	return a.r, a.err
}

func moveOnThread(path string) (Result, error) {
	var res Result
	if err := windows.CoInitializeEx(0, coinitApartmentThreaded|coinitDisableOLE1DDE); err != nil {
		return res, recycle.Keep(recycle.WhyMoveFailed, fmt.Errorf("CoInitializeEx: %w", err))
	}
	defer windows.CoUninitialize()
	op := &operation{}
	keep(op)
	defer drop(op)
	hr, _, _ := syscall.SyscallN(procCoCreateInstance.Addr(), uintptr(unsafe.Pointer(&clsidFileOperation)), 0, clsctxAll,
		uintptr(unsafe.Pointer(&iidFileOperation)), uintptr(unsafe.Pointer(&op.fo)))
	if failed(hr) || op.fo == nil {
		return res, recycle.Keep(recycle.WhyMoveFailed, hrErr("CoCreateInstance(FileOperation)", uint32(hr)))
	}
	defer op.fo.release()
	if hr := op.fo.call(foSetOperationFlags, opFlags); failed(hr) {
		return res, recycle.Keep(recycle.WhyMoveFailed, hrErr("SetOperationFlags", uint32(hr)))
	}
	op.sink = newSink(path)
	defer func() {
		// Our own reference. Windows released its references at Unadvise and at the release of the operation.
		if op.sink.st.refs.Add(-1) <= 0 {
			drop(op.sink)
		}
	}()
	if hr := op.fo.call(foAdvise, uintptr(unsafe.Pointer(op.sink)), uintptr(unsafe.Pointer(&op.cookie))); failed(hr) {
		return res, recycle.Keep(recycle.WhyMoveFailed, hrErr("Advise", uint32(hr)))
	}
	defer op.fo.call(foUnadvise, uintptr(op.cookie))
	p16, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return res, recycle.Keep(recycle.WhyMoveFailed, err)
	}
	keep(p16)
	defer drop(p16)
	hr, _, _ = syscall.SyscallN(procSHCreateItemFromParsingName.Addr(), uintptr(unsafe.Pointer(p16)), 0,
		uintptr(unsafe.Pointer(&iidShellItem)), uintptr(unsafe.Pointer(&op.item)))
	if failed(hr) || op.item == nil {
		return res, recycle.Keep(recycle.WhyMoveFailed, hrErr("SHCreateItemFromParsingName", uint32(hr)))
	}
	defer op.item.release()
	if hr := op.fo.call(foDeleteItem, uintptr(unsafe.Pointer(op.item)), 0); failed(hr) {
		return res, recycle.Keep(recycle.WhyMoveFailed, hrErr("DeleteItem", uint32(hr)))
	}
	res.HR = uint32(op.fo.call(foPerformOperations))
	op.fo.call(foGetAnyOperationsAborted, uintptr(unsafe.Pointer(&op.aborted)))
	res.Aborted = op.aborted != 0
	st := op.sink.st
	res.Refused = st.refused
	res.Unexpected = st.unexpected
	res.Other = st.other
	for _, p := range st.pre {
		res.Pre = append(res.Pre, fmt.Sprintf("0x%X %s", p.flags, p.path))
	}
	for _, p := range st.post {
		res.Post = append(res.Post, fmt.Sprintf("0x%X hr=0x%08X %s -> %s", p.flags, p.hr, p.path, p.newPath))
		if env.Key(p.path) == st.target || (p.path == "" && len(st.post) == 1) {
			res.PostSeen, res.PostHR, res.BinPath = true, p.hr, p.newPath
		}
	}
	return res, nil
}

// Record tells if the Recycle Bin of the volume has a $I record for the original path. It reads the $I file
// next to the $R path that Windows gave (PostDeleteItem). Without that path, it reads the $I files of the
// folder of the user in $Recycle.Bin and looks for a record of the path that is not older than since.
func (s *Shell) Record(path string, r recycle.Receipt, since time.Time) (bool, error) {
	want := env.Key(path)
	if r.BinPath != "" {
		dir, base := filepath.Split(r.BinPath)
		if strings.HasPrefix(strings.ToUpper(base), "$R") {
			rec, err := readIRecord(filepath.Join(dir, "$I"+base[2:]))
			if err == nil && env.Key(rec.Path) == want {
				if _, err := os.Lstat(env.Long(r.BinPath)); err == nil {
					return true, nil
				}
			}
		}
	}
	dir, err := userBin(path)
	if err != nil {
		return false, err
	}
	entries, err := os.ReadDir(env.Long(dir))
	if err != nil {
		return false, err
	}
	for _, e := range entries {
		n := e.Name()
		if len(n) < 3 || !strings.EqualFold(n[:2], "$I") {
			continue
		}
		rec, err := readIRecord(filepath.Join(dir, n))
		if err != nil || env.Key(rec.Path) != want || rec.Deleted.Before(since) {
			continue
		}
		if _, err := os.Lstat(env.Long(filepath.Join(dir, "$R"+n[2:]))); err == nil {
			return true, nil
		}
	}
	return false, nil
}

func readIRecord(p string) (recycle.IRecord, error) {
	b, err := os.ReadFile(env.Long(p))
	if err != nil {
		return recycle.IRecord{}, err
	}
	return recycle.ParseIRecord(b)
}

// userBin gives the folder of the user in the Recycle Bin of the volume of a path: <root>\$Recycle.Bin\<SID>.
func userBin(path string) (string, error) {
	root, err := volumeRoot(path)
	if err != nil {
		return "", err
	}
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "$Recycle.Bin", u.User.Sid.String()), nil
}
