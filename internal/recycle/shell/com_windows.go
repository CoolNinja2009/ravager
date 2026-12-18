//go:build windows

package shell

import (
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"ravager/internal/env"
)

// The COM objects of Windows. A comObj is the memory of a COM object: its first field is the pointer to the
// table of methods. Go never reads more of the object.
type comObj struct{ vtbl *[32]uintptr }

// Method numbers of the tables. The order is the order of the declarations in ShObjIdl_core.h (Windows SDK
// 10.0.26100.0), after the three methods of IUnknown (QueryInterface, AddRef, Release).
const (
	mRelease = 2

	// IFileOperation (MIDL_INTERFACE 947aab5f-0a5c-4c13-b4d6-4bf7836fc9f8)
	foAdvise                  = 3
	foUnadvise                = 4
	foSetOperationFlags       = 5
	foDeleteItem              = 18
	foPerformOperations       = 21
	foGetAnyOperationsAborted = 22

	// IShellItem (MIDL_INTERFACE 43826d1e-e718-42ee-bc55-a1e261c37bfe)
	siGetDisplayName = 5

	// SIGDN_FILESYSPATH (ShObjIdl_core.h, enum _SIGDN)
	sigdnFileSysPath = 0x80058000

	// objbase.h
	coinitApartmentThreaded = 0x2
	coinitDisableOLE1DDE    = 0x4
	// WTypesbase.h: CLSCTX_INPROC_SERVER | CLSCTX_INPROC_HANDLER | CLSCTX_LOCAL_SERVER | CLSCTX_REMOTE_SERVER
	// (CLSCTX_ALL of combaseapi.h).
	clsctxAll = 0x1 | 0x2 | 0x4 | 0x10
)

var (
	// CLSID_FileOperation: ShObjIdl_core.h, class DECLSPEC_UUID("3ad05575-8857-4850-9277-11b85bdb8e09").
	clsidFileOperation = mustGUID("{3AD05575-8857-4850-9277-11B85BDB8E09}")
	iidFileOperation   = mustGUID("{947AAB5F-0A5C-4C13-B4D6-4BF7836FC9F8}")
	iidShellItem       = mustGUID("{43826D1E-E718-42EE-BC55-A1E261C37BFE}")
	// IFileOperationProgressSink: ShObjIdl_core.h, MIDL_INTERFACE("04b0f1a7-9490-44bc-96e1-4296a31252e2").
	iidSink = mustGUID("{04B0F1A7-9490-44BC-96E1-4296A31252E2}")
	// IUnknown: Unknwnbase.h, MIDL_INTERFACE("00000000-0000-0000-C000-000000000046").
	iidUnknown = mustGUID("{00000000-0000-0000-C000-000000000046}")

	modOle32                        = windows.NewLazySystemDLL("ole32.dll")
	modShell32                      = windows.NewLazySystemDLL("shell32.dll")
	procCoCreateInstance            = modOle32.NewProc("CoCreateInstance")
	procSHCreateItemFromParsingName = modShell32.NewProc("SHCreateItemFromParsingName")
	procSHQueryRecycleBinW          = modShell32.NewProc("SHQueryRecycleBinW")
)

func mustGUID(s string) windows.GUID {
	g, err := windows.GUIDFromString(s)
	if err != nil {
		panic(err)
	}
	return g
}

func failed(hr uintptr) bool { return int32(uint32(hr)) < 0 }

// call calls method i of a COM object. The arguments must point to memory that does not move: the fields of
// an operation (on the heap, see live) or the memory of Windows.
func (o *comObj) call(i int, args ...uintptr) uintptr {
	a := make([]uintptr, 0, len(args)+1)
	a = append(a, uintptr(unsafe.Pointer(o)))
	a = append(a, args...)
	r, _, _ := syscall.SyscallN(o.vtbl[i], a...)
	return r
}

func (o *comObj) release() {
	if o != nil {
		o.call(mRelease)
	}
}

// displayName gives the file system path of a shell item, or an empty string.
func displayName(o *comObj, out **uint16) string {
	if o == nil {
		return ""
	}
	*out = nil
	if hr := o.call(siGetDisplayName, sigdnFileSysPath, uintptr(unsafe.Pointer(out))); failed(hr) || *out == nil {
		return ""
	}
	s := windows.UTF16PtrToString(*out)
	windows.CoTaskMemFree(unsafe.Pointer(*out))
	*out = nil
	return s
}

// The progress sink. It is a COM object in Go memory: the first field is the table of methods, which are
// callbacks made with syscall.NewCallback. Windows calls them on the thread of PerformOperations.

type sinkObj struct {
	vtbl *[19]uintptr
	st   *sinkState
}

type preCall struct {
	flags uint32
	path  string
}

type postCall struct {
	flags   uint32
	path    string
	hr      uint32
	newPath string
}

// sinkState records what Windows announced and did.
type sinkState struct {
	refs    atomic.Int32
	target  string // the key of the item to move
	pre     []preCall
	post    []postCall
	refused bool // the sink refused a delete without TSF_DELETE_RECYCLE_IF_POSSIBLE
	// unexpected is true when the sink refused a delete of another item, or an operation that is not a delete.
	unexpected bool
	other      []string // the names of other announcements (rename, move, copy, new)
	name       *uint16  // the out value of GetDisplayName
}

var (
	sinkOnce sync.Once
	sinkVtbl [19]uintptr

	liveMu sync.Mutex
	// live keeps the sinks and the operations alive while Windows can use them. It also makes sure that
	// their memory is on the heap, where it does not move.
	live = map[any]bool{}
)

func keep(v any) {
	liveMu.Lock()
	live[v] = true
	liveMu.Unlock()
}

func drop(v any) {
	liveMu.Lock()
	delete(live, v)
	liveMu.Unlock()
}

func newSink(target string) *sinkObj {
	sinkOnce.Do(initVtbl)
	s := &sinkObj{vtbl: &sinkVtbl, st: &sinkState{target: env.Key(target)}}
	s.st.refs.Store(1)
	keep(s)
	return s
}

func initVtbl() {
	ok0 := func(this *sinkObj) uintptr { return sOK }
	ok1 := func(this *sinkObj, a uintptr) uintptr { return sOK }
	ok2 := func(this *sinkObj, a, b uintptr) uintptr { return sOK }
	// A recycle announces only deletes (seen in all the runs of the real-bin tests). Any other operation is
	// not expected: the sink refuses it, and the item is kept.
	other := func(name string) func(*sinkObj) {
		return func(this *sinkObj) {
			this.st.other = append(this.st.other, name)
			this.st.unexpected = true
		}
	}
	preRename, postRename := other("PreRenameItem"), other("PostRenameItem")
	preMove, postMove := other("PreMoveItem"), other("PostMoveItem")
	preCopy, postCopy := other("PreCopyItem"), other("PostCopyItem")
	preNew, postNew := other("PreNewItem"), other("PostNewItem")
	sinkVtbl = [19]uintptr{
		0: syscall.NewCallback(func(this *sinkObj, riid *windows.GUID, ppv *uintptr) uintptr {
			if ppv == nil {
				return eAbort
			}
			if riid != nil && (*riid == iidUnknown || *riid == iidSink) {
				*ppv = uintptr(unsafe.Pointer(this))
				this.st.refs.Add(1)
				return sOK
			}
			*ppv = 0
			return eNoInterface
		}),
		1: syscall.NewCallback(func(this *sinkObj) uintptr { return uintptr(this.st.refs.Add(1)) }),
		2: syscall.NewCallback(func(this *sinkObj) uintptr {
			n := this.st.refs.Add(-1)
			if n <= 0 {
				drop(this)
			}
			return uintptr(n)
		}),
		3:  syscall.NewCallback(ok0), // StartOperations
		4:  syscall.NewCallback(ok1), // FinishOperations(hrResult)
		5:  syscall.NewCallback(func(this *sinkObj, a, b, c uintptr) uintptr { preRename(this); return eAbort }),
		6:  syscall.NewCallback(func(this *sinkObj, a, b, c, d, e uintptr) uintptr { postRename(this); return eAbort }),
		7:  syscall.NewCallback(func(this *sinkObj, a, b, c, d uintptr) uintptr { preMove(this); return eAbort }),
		8:  syscall.NewCallback(func(this *sinkObj, a, b, c, d, e, f uintptr) uintptr { postMove(this); return eAbort }),
		9:  syscall.NewCallback(func(this *sinkObj, a, b, c, d uintptr) uintptr { preCopy(this); return eAbort }),
		10: syscall.NewCallback(func(this *sinkObj, a, b, c, d, e, f uintptr) uintptr { postCopy(this); return eAbort }),
		// PreDeleteItem(DWORD dwFlags, IShellItem *psiItem)
		11: syscall.NewCallback(func(this *sinkObj, flags uintptr, psi *comObj) uintptr {
			st := this.st
			f := uint32(flags)
			p := displayName(psi, &st.name)
			st.pre = append(st.pre, preCall{flags: f, path: p})
			if !insideTarget(p, st.target) {
				st.unexpected = true
				return eAbort
			}
			ans := preDeleteAnswer(f)
			if ans != sOK {
				st.refused = true
			}
			return uintptr(ans)
		}),
		// PostDeleteItem(DWORD dwFlags, IShellItem *psiItem, HRESULT hrDelete, IShellItem *psiNewlyCreated)
		12: syscall.NewCallback(func(this *sinkObj, flags uintptr, psi *comObj, hr uintptr, psiNew *comObj) uintptr {
			st := this.st
			st.post = append(st.post, postCall{flags: uint32(flags), path: displayName(psi, &st.name), hr: uint32(hr),
				newPath: displayName(psiNew, &st.name)})
			return sOK
		}),
		13: syscall.NewCallback(func(this *sinkObj, a, b, c uintptr) uintptr { preNew(this); return eAbort }),
		14: syscall.NewCallback(func(this *sinkObj, a, b, c, d, e, f, g uintptr) uintptr { postNew(this); return eAbort }),
		15: syscall.NewCallback(ok2), // UpdateProgress(iWorkTotal, iWorkSoFar)
		16: syscall.NewCallback(ok0), // ResetTimer
		17: syscall.NewCallback(ok0), // PauseTimer
		18: syscall.NewCallback(ok0), // ResumeTimer
	}
}
