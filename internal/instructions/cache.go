package instructions

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// Cache keeps each workspace's instructions in memory and rereads them when
// a watched file changes, as opencode's instruction discovery does. A model
// step gets the cached snapshot, so it costs no disk read.
type Cache struct {
	ctx       context.Context
	cancel    context.CancelFunc
	globalDir string
	homeDir   string

	mu      sync.Mutex
	entries map[string]*cacheEntry
	closed  bool
	wg      sync.WaitGroup
}

type cacheEntry struct {
	snapshot Snapshot
	watching bool
}

// NewCache starts a cache whose global files live in globalDir. Reads of the
// files themselves happen on the first snapshot and when a watch reports a
// change.
func NewCache(globalDir string) *Cache {
	home, _ := os.UserHomeDir()
	ctx, cancel := context.WithCancel(context.Background())
	return &Cache{
		ctx:       ctx,
		cancel:    cancel,
		globalDir: globalDir,
		homeDir:   home,
		entries:   map[string]*cacheEntry{},
	}
}

// Watch reads the workspace's instructions once and starts watching them
// for changes. It is safe to call more than once.
func (c *Cache) Watch(workspace string) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	entry := c.entries[workspace]
	if entry == nil {
		entry = &cacheEntry{}
		c.entries[workspace] = entry
	}
	if entry.watching {
		c.mu.Unlock()
		return
	}
	entry.watching = true
	c.mu.Unlock()

	// Subscribe first, as opencode does, so a save while the files are read
	// is not lost between the two.
	c.watch(workspace)
	c.Refresh(workspace)
}

// Snapshot returns the workspace's current instructions without reading the
// files again. The first call loads them and starts the watches.
func (c *Cache) Snapshot(workspace string) Snapshot {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return Snapshot{}
	}
	if _, ok := c.entries[workspace]; !ok {
		c.entries[workspace] = &cacheEntry{}
	}
	c.mu.Unlock()

	c.Watch(workspace)

	c.mu.Lock()
	snapshot := copySnapshot(c.entries[workspace].snapshot)
	c.mu.Unlock()
	return snapshot
}

// Refresh rereads a workspace's files now. Tests use it to stand in for a
// watch event.
func (c *Cache) Refresh(workspace string) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()

	snapshot := Discover(workspace, c.globalDir, c.homeDir)
	c.mu.Lock()
	if entry := c.entries[workspace]; entry != nil {
		entry.snapshot = snapshot
	}
	c.mu.Unlock()
}

// Close stops the watches and waits for them to release their handles.
func (c *Cache) Close() {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.cancel()
	c.mu.Unlock()
	c.wg.Wait()
}

// watch starts one directory watch per place instructions may appear. A
// missing AGENTS.md is watched through its directory, so creating it counts
// as a change.
func (c *Cache) watch(workspace string) {
	for _, dir := range c.dirs(workspace) {
		c.wg.Add(1)
		go func(dir string) {
			defer c.wg.Done()
			watcher, err := mygo.WatchFiles(c.ctx, dir, mygo.FileWatchOptions{
				Debounce: 100 * time.Millisecond,
				Ignore:   ignoreOtherFiles,
			})
			if err != nil {
				return
			}
			defer watcher.Close()
			for {
				events, err := watcher.Next(c.ctx)
				if err != nil {
					return
				}
				if len(events) > 0 {
					c.Refresh(workspace)
				}
			}
		}(dir)
	}
}

func (c *Cache) dirs(workspace string) []string {
	var dirs []string
	seen := map[string]bool{}
	add := func(dir string) {
		if dir == "" {
			return
		}
		dir = filepath.Clean(dir)
		if seen[dir] {
			return
		}
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			return
		}
		seen[dir] = true
		dirs = append(dirs, dir)
	}

	add(c.globalDir)
	if c.homeDir != "" {
		add(filepath.Join(c.homeDir, ".claude"))
	}
	if workspace != "" {
		workspace = filepath.Clean(workspace)
		root := projectRoot(workspace)
		for dir := workspace; ; {
			add(dir)
			if samePath(dir, root) {
				break
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return dirs
}

// ignoreOtherFiles keeps a directory watch to the instruction files, so an
// edit to any other file in a project directory is not reported.
func ignoreOtherFiles(path string, isDir bool) bool {
	if isDir {
		return true
	}
	name := strings.ToLower(filepath.Base(path))
	return name != "agents.md" && name != "claude.md"
}

func copySnapshot(snapshot Snapshot) Snapshot {
	if snapshot.Digests == nil {
		return snapshot
	}
	digests := make(map[string]string, len(snapshot.Digests))
	for path, digest := range snapshot.Digests {
		digests[path] = digest
	}
	return Snapshot{Text: snapshot.Text, Digests: digests}
}
