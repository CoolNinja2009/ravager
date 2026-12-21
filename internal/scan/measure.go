package scan

import (
	"context"
	"errors"
	"sync"
	"time"

	"ravager/internal/env"
)

// ErrFolderReparse tells that a folder became a reparse point after the walker saw it. The exact reader does
// not list it.
var ErrFolderReparse = errors.New("the folder is a reparse point")

// Usage is the result of the exact measure of one tree (phase 2).
type Usage struct {
	// Rec is the record of the tree. Rec.Files counts names and Rec.Size adds the logical size of each name.
	Rec Rec
	// Alloc is the space that a clean gives back: the allocated bytes, with each file ID one time, without
	// Shared.
	Alloc int64
	// Shared is the allocated bytes of files that have more links than the names in the tree. A link outside
	// the tree keeps them alive. Only a measure with links gives this.
	Shared int64
	// Access is the newest last access time of the files.
	Access time.Time
	// Days counts the access times of the files by day, for the test of bulk days (bulk.go).
	Days AccessDays
	// Created is the newest creation time of the files.
	Created time.Time
	// LinkErrors counts the files that the link check could not open for a reason that is not expected.
	LinkErrors int64
}

type idUse struct {
	alloc int64
	names uint32
	links uint32
}

// MeasureExact measures one folder with the exact reader. It obeys the same rules as Walk: no reparse point
// is entered, and an online-only file counts 0 bytes and is never opened. Two names of one file in the tree
// count one time (the tree is on one volume, so the file ID is the key: no mount point is entered). When links
// is true, it also needs the number of links of each file: from the entry when the reader gives it (macOS and
// Linux), else it opens each file for its attributes on the workers of the walk (Windows). The set of file IDs
// exists only during the call. cfg.ReadDir replaces the reader (tests); the default is ReadDirExact.
func MeasureExact(ctx context.Context, path string, cfg Config, links bool) (Usage, error) {
	if cfg.ReadDir == nil {
		cfg.ReadDir = ReadDirExact
	}
	var mu sync.Mutex
	cfg.Complete = true
	u := Usage{Days: AccessDays{}}
	ids := map[uint64]idUse{}
	var linkErrOnce sync.Once
	inner := cfg.Visit
	onSkip := cfg.OnSkip
	cfg.Visit = func(d *Dir) Decision {
		type one struct {
			id    uint64
			alloc int64
			links uint32
		}
		var list []one
		var access, created time.Time
		days := AccessDays{}
		var lerrs int64
		for i := range d.Entries {
			e := &d.Entries[i]
			if e.Err != nil || e.Dir || e.Reparse || e.Cloud || e.Mount {
				continue
			}
			ac := TrustedAccess(e.Access, e.Created, e.Changed)
			if ac.After(access) {
				access = ac
			}
			days.Add(ac)
			if e.Created.After(created) {
				created = e.Created
			}
			o := one{id: e.ID, alloc: e.Alloc}
			switch {
			case links && e.Links > 0:
				// The reader gave the number of links (macOS and Linux): no file is opened.
				o.links = e.Links
			case links:
				p := env.Join(d.Path, e.Name)
				n, hid, err := FileLinks(p)
				switch {
				case err == nil:
					o.links = n
					if o.id == 0 && n > 1 {
						o.id = hid
					}
				case !quietLinkError(err):
					lerrs++
					if onSkip != nil {
						linkErrOnce.Do(func() { onSkip(p, errWhy(err), err) })
					}
				}
			}
			list = append(list, o)
		}
		mu.Lock()
		u.Rec.Merge(&d.Rec)
		if access.After(u.Access) {
			u.Access = access
		}
		if created.After(u.Created) {
			u.Created = created
		}
		u.LinkErrors += lerrs
		u.Days.Merge(days)
		for _, o := range list {
			switch {
			case o.id == 0, links && o.links == 1:
				// No key, or one link only: the file cannot have a second name.
				u.Alloc += o.alloc
			default:
				v := ids[o.id]
				v.alloc = max(v.alloc, o.alloc)
				v.names++
				v.links = max(v.links, o.links)
				ids[o.id] = v
			}
		}
		mu.Unlock()
		if inner != nil {
			return inner(d)
		}
		return Decision{}
	}
	err := Walk(ctx, []string{path}, cfg)
	for _, v := range ids {
		if v.links > v.names {
			u.Shared += v.alloc
		} else {
			u.Alloc += v.alloc
		}
	}
	return u, err
}

// FileUsage gives the measure of one file from its folder entry. An online-only file counts 0 bytes. The
// record counts the file name as a secret name when it is one.
func FileUsage(e Entry) Usage {
	u := Usage{Days: AccessDays{}}
	size, alloc := e.Size, e.Alloc
	if e.Cloud {
		size, alloc = 0, 0
	}
	u.Rec.AddFile(e.Name, size, e.Mod)
	if IsSecretName(e.Name) {
		u.Rec.Secrets = 1
	}
	ac := TrustedAccess(e.Access, e.Created, e.Changed)
	u.Alloc, u.Access, u.Created = alloc, ac, e.Created
	u.Days.Add(ac)
	return u
}
