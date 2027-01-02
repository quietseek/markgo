package main

import (
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

type workspaceWatcher struct {
	w    *fsnotify.Watcher
	stop chan struct{}
}

func startWorkspaceWatcher(root string, onChange func()) *workspaceWatcher {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		log.Printf("workspace watcher init failed: %v", err)
		return nil
	}

	addDirTree := func(base string) {
		_ = filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}
			name := d.Name()
			if path != root && (name == ".git" || name == ".trash" || name == "node_modules") {
				return filepath.SkipDir
			}
			_ = w.Add(path)
			return nil
		})
	}
	addDirTree(root)

	ww := &workspaceWatcher{w: w, stop: make(chan struct{})}
	go func() {
		var timer *time.Timer
		var timerCh <-chan time.Time
		schedule := func() {
			if timer == nil {
				timer = time.NewTimer(300 * time.Millisecond)
				timerCh = timer.C
			} else {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(300 * time.Millisecond)
			}
		}

		for {
			select {
			case <-ww.stop:
				if timer != nil {
					timer.Stop()
				}
				return
			case ev, ok := <-w.Events:
				if !ok {
					return
				}
				if strings.Contains(ev.Name, string(filepath.Separator)+".trash") || strings.Contains(ev.Name, string(filepath.Separator)+".git") {
					continue
				}
				if ev.Has(fsnotify.Create) {
					if st, err := os.Stat(ev.Name); err == nil && st.IsDir() {
						addDirTree(ev.Name)
					}
				}
				if ev.Has(fsnotify.Create) || ev.Has(fsnotify.Remove) || ev.Has(fsnotify.Rename) {
					schedule()
				}
			case err, ok := <-w.Errors:
				if !ok {
					return
				}
				log.Printf("workspace watcher error: %v", err)
			case <-timerCh:
				timer = nil
				timerCh = nil
				onChange()
			}
		}
	}()
	return ww
}

func (ww *workspaceWatcher) UnwatchTree(root string) {
	if ww == nil || ww.w == nil {
		return
	}
	root = filepath.Clean(root)
	for _, p := range ww.w.WatchList() {
		if isWithin(filepath.Clean(p), root) {
			_ = ww.w.Remove(p)
		}
	}
}

func (ww *workspaceWatcher) Close() {
	if ww == nil {
		return
	}
	close(ww.stop)
	_ = ww.w.Close()
}
