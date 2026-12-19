package fixtime

import (
	"os"
	"sync"
	"time"

	"ravager/internal/env"
)

// Times keeps the creation times and the access times that a test gives to the files of a fixture. On Windows
// the real file gets the time (a creation time through SetCreated, an access time through os.Chtimes), and the
// reader of the engine needs no help. On macOS and Linux the creation time cannot be set, and the access time
// of a volume is often not a sign of use, so the test gives the times to the reader of the engine: it asks
// Created and Access for each entry (see the helper of the tests of the engine).
type Times struct {
	mu      sync.Mutex
	created map[string]time.Time
	access  map[string]time.Time
}

// NewTimes makes an empty list of times.
func NewTimes() *Times {
	return &Times{created: map[string]time.Time{}, access: map[string]time.Time{}}
}

// Hook is true when a test must give the times to the reader of the engine. It is false on Windows.
func Hook() bool { return !Settable }

// SetCreated sets the creation time of a path. On Windows it sets the time of the file. On macOS and Linux it
// keeps the time in the list.
func (t *Times) SetCreated(path string, c time.Time) error {
	if Settable {
		return SetCreated(path, c)
	}
	t.mu.Lock()
	t.created[env.Key(path)] = c
	t.mu.Unlock()
	return nil
}

// SetTimes sets the write time and the access time of a path, and keeps the access time in the list. The
// write time is always real.
func (t *Times) SetTimes(path string, access, write time.Time) error {
	if err := os.Chtimes(env.Long(path), access, write); err != nil {
		return err
	}
	t.mu.Lock()
	t.access[env.Key(path)] = access
	t.mu.Unlock()
	return nil
}

// Created gives the creation time that SetCreated kept for a path.
func (t *Times) Created(path string) (time.Time, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	c, ok := t.created[env.Key(path)]
	return c, ok
}

// Access gives the access time that SetTimes kept for a path.
func (t *Times) Access(path string) (time.Time, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	c, ok := t.access[env.Key(path)]
	return c, ok
}

// Default is the list of times of the process. Each test uses its own temporary folder, so the paths in the list
// never clash. The fixture and the tests of the engine use this list.
var Default = NewTimes()
