package scan

import (
	"context"
	"strings"
	"sync"
	"time"

	"ravager/internal/env"
)

// NewestWrite finds the newest write time of the files below root. The function skip says which
// sub folders the walk must not enter (it gets the full path). When a file is newer than stopAfter, the walk
// stops at once: the caller only needs to know that. A zero stopAfter never stops the walk.
func NewestWrite(ctx context.Context, root string, skip func(path string) bool, stopAfter time.Time, cfg Config) (time.Time, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var mu sync.Mutex
	var newest time.Time
	cfg.Visit = func(d *Dir) Decision {
		mu.Lock()
		if d.Rec.Newest.After(newest) {
			newest = d.Rec.Newest
		}
		stop := !stopAfter.IsZero() && newest.After(stopAfter)
		mu.Unlock()
		if stop {
			cancel()
			return Decision{}
		}
		var dec Decision
		if skip != nil {
			for _, e := range d.Entries {
				if e.Dir && skip(env.Join(d.Path, e.Name)) {
					if dec.Skip == nil {
						dec.Skip = map[string]bool{}
					}
					dec.Skip[strings.ToLower(e.Name)] = true
				}
			}
		}
		return dec
	}
	err := Walk(ctx, []string{root}, cfg)
	mu.Lock()
	defer mu.Unlock()
	if !stopAfter.IsZero() && newest.After(stopAfter) {
		return newest, nil
	}
	return newest, err
}
