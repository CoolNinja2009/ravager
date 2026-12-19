// Package shell is the real Recycle Bin of Windows. It moves an item with the Windows Shell
// (IFileOperation::DeleteItem with FOFX_RECYCLEONDELETE and no UI). A progress sink stops the operation when
// Windows is about to delete an item permanently. Only cmd/ravager can import this package (see
// internal/archtest). See DESIGN.md section 8.
//
// The sources of each Windows detail (interface IDs, method order, flag values) are the Windows SDK headers
// 10.0.26100.0 (ShObjIdl_core.h, shellapi.h, sherrors.h, WTypesbase.h, objbase.h, Unknwnbase.h) and the
// pages of IFileOperation and IFileOperationProgressSink on learn.microsoft.com.
package shell

import (
	"fmt"
	"path/filepath"

	"ravager/internal/env"

	"ravager/internal/recycle"
)

// Values from the Windows SDK. The file and line are in the comment of each value.
const (
	// TSF_DELETE_RECYCLE_IF_POSSIBLE (ShObjIdl_core.h, enum _TRANSFER_SOURCE_FLAGS): "Recycle on file delete,
	// if possible."
	tsfDeleteRecycleIfPossible = 0x80

	fofSilent           = 0x0004     // shellapi.h FOF_SILENT
	fofNoConfirmation   = 0x0010     // shellapi.h FOF_NOCONFIRMATION
	fofAllowUndo        = 0x0040     // shellapi.h FOF_ALLOWUNDO
	fofNoConfirmMkdir   = 0x0200     // shellapi.h FOF_NOCONFIRMMKDIR
	fofNoErrorUI        = 0x0400     // shellapi.h FOF_NOERRORUI
	fofxRecycleOnDelete = 0x00080000 // ShObjIdl_core.h FOFX_RECYCLEONDELETE
	fofxEarlyFailure    = 0x00100000 // ShObjIdl_core.h FOFX_EARLYFAILURE
	// fofNoUI is FOF_NO_UI of shellapi.h.
	fofNoUI = fofSilent | fofNoConfirmation | fofNoErrorUI | fofNoConfirmMkdir

	// opFlags are the flags of the operation: no UI, recycle, and stop at the first error.
	opFlags = fofNoUI | fofAllowUndo | fofxRecycleOnDelete | fofxEarlyFailure

	sOK          = 0
	eAbort       = 0x80004004 // winerror.h E_ABORT
	eNoInterface = 0x80004002 // winerror.h E_NOINTERFACE

	// sherrors.h
	hrUserCancelled    = 0x80270000 // COPYENGINE_E_USER_CANCELLED
	hrSharingSrc       = 0x80270027 // COPYENGINE_E_SHARING_VIOLATION_SRC
	hrSharingDest      = 0x80270028 // COPYENGINE_E_SHARING_VIOLATION_DEST (seen for a locked file in a folder)
	hrRecycleForceNuke = 0x80270036 // COPYENGINE_E_RECYCLE_FORCE_NUKE
	hrRecycleTooBig    = 0x80270037 // COPYENGINE_E_RECYCLE_SIZE_TOO_BIG
	hrRecyclePathLong  = 0x80270038 // COPYENGINE_E_RECYCLE_PATH_TOO_LONG
	hrRecycleNoBin     = 0x8027003A // COPYENGINE_E_RECYCLE_BIN_NOT_FOUND
	// HRESULT_FROM_WIN32 of ERROR_SHARING_VIOLATION (32) and ERROR_LOCK_VIOLATION (33).
	hrSharing = 0x80070020
	hrLock    = 0x80070021
)

// allowDelete is the decision of the sink in PreDeleteItem. Windows announces each delete. When the flag
// TSF_DELETE_RECYCLE_IF_POSSIBLE is not set, Windows would delete the item permanently: the sink returns
// E_ABORT, which cancels this delete and all the operations that wait (learn.microsoft.com,
// IFileOperationProgressSink::PreDeleteItem, "Return value").
func allowDelete(flags uint32) bool { return flags&tsfDeleteRecycleIfPossible != 0 }

// preDeleteAnswer is the HRESULT of PreDeleteItem for the flags.
func preDeleteAnswer(flags uint32) uint32 {
	if allowDelete(flags) {
		return sOK
	}
	return eAbort
}

// insideTarget tells if the path that Windows announced is the target (a key) or inside it. An empty path
// (Windows gave no file system path) is accepted: the flags still decide.
func insideTarget(announced, target string) bool {
	if announced == "" {
		return true
	}
	k := env.Key(announced)
	return k == target || env.Strictly(k, target)
}

// whyOfHR gives the why code of a failed delete.
func whyOfHR(hr uint32) string {
	switch hr {
	case hrSharing, hrLock, hrSharingSrc, hrSharingDest:
		return recycle.WhyInUse
	case hrRecycleForceNuke, hrRecycleNoBin:
		return recycle.WhyNoBin
	case hrRecycleTooBig:
		return recycle.WhyTooLarge
	case hrRecyclePathLong:
		return recycle.WhyPathTooLong
	}
	return recycle.WhyMoveFailed
}

func hrErr(what string, hr uint32) error { return fmt.Errorf("%s: HRESULT 0x%08X", what, hr) }

// The path limit of the Recycle Bin (experiment of DESIGN.md section 12, item 12, Windows 11 build 26300,
// LongPathsEnabled=1): the bin refuses a folder when the full path of a file in it, at its old place, has more
// than maxFullPath characters. The length of the path in the bin does not count, and a folder with no file
// in it is not refused. The sink then stops the permanent delete (permanent_delete).
const (
	maxFullPath = 259 // MAX_PATH (260) less the end of the string
	// limitMargin is the margin of PathLimit. The fold treats folders like files, which is a second margin.
	limitMargin = 10
)

// pathLimit is the rule of PathLimit for a path. It never gives 0, which means "no
// limit": a limit of 0 or less gives -1.
func pathLimit(path string) int {
	l := maxFullPath - recycle.PathLen(filepath.Clean(env.Short(path))) - 1 - limitMargin
	if l <= 0 {
		return -1
	}
	return l
}

// smaller gives the smaller capacity. 0 means "not known yet".
func smaller(have, c int64) int64 {
	if have <= 0 || (c > 0 && c < have) {
		return c
	}
	return have
}
