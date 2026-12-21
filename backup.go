package main

import (
	"context"
	"time"

	"github.com/quietseek/markgo/internal/backup"
	"github.com/quietseek/markgo/internal/settings"
)

func (b *Bridge) backupManager() *backup.Manager {
	r := b.owner
	r.backupOnce.Do(func() {
		r.backup = backup.NewManager(backup.Host{
			DataDir: r.store.Dir(),
			Config:  func() settings.BackupConfig { return r.store.Get().Backup },
			Workspace: func() string {
				if ws := r.activeSession().sessionSettings().LastWorkspace; ws != "" {
					return ws
				}
				return r.store.Get().LastWorkspace
			},
			OnStatus: func(s backup.Status) {
				r.emit("backup:status", s)
			},
		})
	})
	return r.backup
}

func (b *Bridge) BackupStatus(ctx context.Context) backup.Status {
	return b.backupManager().Status()
}

func (b *Bridge) BackupTest(ctx context.Context) backup.TestResult {
	testCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return b.backupManager().TestConnection(testCtx)
}

func (b *Bridge) BackupNow(ctx context.Context) backup.RunResult {
	s := b.session(ctx)
	ws := s.sessionSettings().LastWorkspace
	if ws == "" {
		ws = b.store.Get().LastWorkspace
	}
	return b.backupManager().Run(ctx, ws)
}
