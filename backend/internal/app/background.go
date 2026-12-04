package app

import (
	"context"
	"time"
)

// StartBackground starts the daily-digest ticker (when enabled).
func (a *App) StartBackground() {
	if a.Digest == nil || !a.Cfg.DigestEnabled {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.stop = cancel
	go a.Digest.Run(ctx)
}

// StopBackground stops background work, then delivers queued plugin events
// and shuts the plugins down.
func (a *App) StopBackground() {
	if a.stop != nil {
		a.stop()
	}
	a.Events.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	a.Plugins.Shutdown(ctx)
}
