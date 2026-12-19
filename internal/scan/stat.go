package scan

import (
	"encoding/binary"
	"sync"
	"time"

	"ravager/internal/env"
)

// This file has the decisions of the readers of macOS and Linux as pure code. The files with the system calls
// (attr_unix.go, exact_unix.go, stat_linux.go, stat_darwin.go, volume_linux.go, volume_darwin.go) only fill
// statInfo and call these functions, so the tests on each host can run the decisions.

// The type bits of st_mode (sys/stat.h). Linux and macOS use the same values. The files of each system check
// them against golang.org/x/sys/unix when they compile.
const (
	modeType = 0xF000 // S_IFMT
	modeDir  = 0x4000 // S_IFDIR
	modeReg  = 0x8000 // S_IFREG
	modeLink = 0xA000 // S_IFLNK
)

// sfDataless is SF_DATALESS of macOS (sys/stat.h): the file or the folder is online-only. Its content is on a
// server, and a read or a listing downloads it.
const sfDataless = 0x40000000

// The mount flags of macOS (sys/mount.h) for the access time.
const (
	mntNoAtime     = 0x10000000 // MNT_NOATIME
	mntStrictAtime = 0x80000000 // MNT_STRICTATIME
)

// statInfo is the data of one lstat, fstatat or statx result, in a form that has no build tag.
type statInfo struct {
	Mode   uint32 // st_mode: the type bits and the permissions
	Dev    uint64 // the device number
	Ino    uint64 // the inode number
	Nlink  uint64 // the number of hard links
	Size   int64  // the logical size
	Blocks int64  // the allocated blocks, in units of 512 bytes
	Mtime  time.Time
	Atime  time.Time
	Ctime  time.Time // the change time of the inode
	Btime  time.Time // the creation time, when HasBtime is true
	// HasBtime is true when the file system gives the creation time.
	HasBtime bool
	// Flags is st_flags of macOS (for example SF_DATALESS). It is 0 on Linux.
	Flags uint32
	// MountRoot is STATX_ATTR_MOUNT_ROOT of Linux, and MountRootKnown tells that the kernel gives this bit. On
	// macOS markMountRoot sets both for a folder that statfs gives as the mount point of its volume.
	MountRoot      bool
	MountRootKnown bool
	// AutoMount is STATX_ATTR_AUTOMOUNT of Linux: an automount point. An entry into it mounts a file system.
	AutoMount bool
	// MntID is stx_mnt_id of Linux, when HasMntID is true.
	MntID    uint64
	HasMntID bool
}

// isMountPoint tells if the entry s in the folder dir is the root of another file system. A link is never a
// mount point. On Linux STATX_ATTR_MOUNT_ROOT and another mount ID also find a bind mount of the same file
// system. An automount point counts as a mount point, because an entry into it mounts a file system.
//
// The device number rule: a folder whose device number differs from the device number of its folder is a
// mount point (also a Btrfs subvolume: this protects more). An entry that is not a folder uses this rule only
// when the kernel does not give the mount root bit (an old kernel, macOS). When the kernel gives the bit, such
// an entry is a mount point only from the kernel data, because on overlayfs with more than one lower file
// system a regular file can have another device number than its folder and is not a mount point.
func isMountPoint(s, dir statInfo) bool {
	kind := s.Mode & modeType
	if kind == modeLink {
		return false
	}
	switch {
	case s.MountRootKnown && s.MountRoot:
		return true
	case s.AutoMount:
		return true
	case s.HasMntID && dir.HasMntID && s.MntID != dir.MntID:
		return true
	case s.MountRootKnown && kind != modeDir:
		return false
	}
	return s.Dev != dir.Dev
}

// creationTime gives the creation time of an entry. When the file system does not give it (Linux without
// stx_btime, or a birth time of 0 on macOS), it gives the change time of the inode, which is never older than
// the creation.
func creationTime(s statInfo) time.Time {
	if s.HasBtime && !s.Btime.IsZero() {
		return s.Btime
	}
	return s.Ctime
}

// entryOfStat makes the entry of one name from its stat data and the stat data of its folder. A symbolic
// link is Reparse. A socket, a pipe or a device is an entry of 0 bytes (the reader never opens it). An
// online-only file (SF_DATALESS) is Cloud. An online-only folder is Cloud and Reparse, so the walker does not
// enter it (a listing downloads its content). exact is true for the exact reader: then Alloc is the allocated
// size and ID is the inode number. Else Alloc is the logical size and ID is 0. The access time is in the entry
// only when atimeOK is true (the access time of the volume is a sign of use).
func entryOfStat(name string, s, dir statInfo, exact, atimeOK bool) Entry {
	kind := s.Mode & modeType
	e := Entry{
		Name:    name,
		Dir:     kind == modeDir,
		Reparse: kind == modeLink,
		Cloud:   s.Flags&sfDataless != 0,
		Mod:     s.Mtime,
		Created: creationTime(s),
		Mount:   isMountPoint(s, dir),
		Links:   uint32(min(s.Nlink, uint64(^uint32(0)))),
		Exact:   exact,
	}
	if e.Dir && e.Cloud {
		e.Reparse = true
	}
	if kind == modeReg {
		e.Size, e.Alloc = s.Size, s.Size
		if exact {
			e.Alloc = s.Blocks * 512
		}
	}
	if exact {
		e.ID = s.Ino
	}
	if atimeOK {
		e.Access = s.Atime
	}
	return e
}

// atimeUsableMac tells if the access time of a macOS volume is a sign of use. The default of APFS updates the
// access time only when it is older than the write time, so only a volume with MNT_STRICTATIME and without
// MNT_NOATIME counts.
func atimeUsableMac(flags uint32) bool {
	return flags&mntStrictAtime != 0 && flags&mntNoAtime == 0
}

// mountOf gives the mount of /proc/self/mountinfo that holds the path: the longest mount point that is the
// path or a folder above it. When two mounts have the same mount point, the later line wins (it is mounted on
// top of the other).
func mountOf(mounts []env.Mount, path string) (env.Mount, bool) {
	st := env.StyleOf(env.Linux)
	best, found := env.Mount{}, false
	for _, m := range mounts {
		if m.Point == "" || !st.Within(path, m.Point) {
			continue
		}
		if !found || len(st.Clean(m.Point)) >= len(st.Clean(best.Point)) {
			best, found = m, true
		}
	}
	return best, found
}

// atimeUsableLinux tells if the access time of the volume of a path is a sign of use, from the mount options
// of /proc/self/mountinfo. noatime gives false. relatime (the default) and strictatime are usable: with
// relatime the access time is at most one day old when a file is read. A path with no mount gives false.
func atimeUsableLinux(mounts []env.Mount, path string) bool {
	m, ok := mountOf(mounts, path)
	if !ok {
		return false
	}
	return !m.Option("noatime")
}

// parseLastUsed reads the value of the extended attribute com.apple.lastuseddate#PS of macOS: 16 bytes, the
// seconds and the nanoseconds since 1970 as two little-endian 64-bit numbers. It refuses another length, a
// value that is not valid and a time after now.
func parseLastUsed(b []byte, now time.Time) (time.Time, bool) {
	if len(b) != 16 {
		return time.Time{}, false
	}
	sec := int64(binary.LittleEndian.Uint64(b[0:8]))
	nsec := int64(binary.LittleEndian.Uint64(b[8:16]))
	if sec <= 0 || nsec < 0 || nsec >= 1e9 {
		return time.Time{}, false
	}
	t := time.Unix(sec, nsec)
	if t.After(now) {
		return time.Time{}, false
	}
	return t, true
}

// needsLastUsed tells if the exact reader of macOS reads com.apple.lastuseddate#PS of an entry: only of a
// regular file that is not online-only. A link, a folder, a special file and an online-only file are never
// read.
func needsLastUsed(s statInfo) bool {
	return s.Mode&modeType == modeReg && s.Flags&sfDataless == 0
}

// newerTime gives the newer of two times.
func newerTime(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// atimeCache keeps the access time decision for each device number, so a tree needs one lookup for each
// volume.
type atimeCache struct {
	mu sync.Mutex
	m  map[uint64]bool
}

// get gives the decision for the device. It calls decide one time for each device.
func (c *atimeCache) get(dev uint64, decide func() bool) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if v, ok := c.m[dev]; ok {
		return v
	}
	if c.m == nil {
		c.m = map[uint64]bool{}
	}
	v := decide()
	c.m[dev] = v
	return v
}
