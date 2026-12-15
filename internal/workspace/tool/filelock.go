package tool

import (
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

type pathLock struct {
	mu   sync.Mutex
	refs int
}

var pathLocks = struct {
	sync.Mutex
	byPath map[string]*pathLock
}{byPath: map[string]*pathLock{}}

// lockPath serializes file mutations on one canonical path and returns the unlock function.
func lockPath(path string) func() {
	key := filepath.Clean(path)
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	pathLocks.Lock()
	entry := pathLocks.byPath[key]
	if entry == nil {
		entry = &pathLock{}
		pathLocks.byPath[key] = entry
	}
	entry.refs++
	pathLocks.Unlock()
	entry.mu.Lock()
	return func() {
		entry.mu.Unlock()
		pathLocks.Lock()
		entry.refs--
		if entry.refs == 0 {
			delete(pathLocks.byPath, key)
		}
		pathLocks.Unlock()
	}
}
