package app

import "context"

// StartBackground starts the daily-digest ticker (when enabled).
func (a *App) StartBackground() {
	if a.Digest == nil || !a.Cfg.DigestEnabled {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.stop = cancel
	go a.Digest.Run(ctx)
}

// StopBackground stops background work.
func (a *App) StopBackground() {
	if a.stop != nil {
		a.stop()
	}
}
