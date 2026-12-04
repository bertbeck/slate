// Package plugins loads compiled-in plugins, gives each one a Host backed by
// the core services, enforces its manifest, and mounts its routes.
package plugins

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"gorm.io/gorm"

	sdk "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"

	"slate/internal/events"
	"slate/internal/features/items"
	"slate/internal/features/projects"
	"slate/internal/features/workspaces"
)

// handlerTimeout bounds one plugin event handler.
const handlerTimeout = 10 * time.Second

// Deps are the core services a Host is built on.
type Deps struct {
	DB         *gorm.DB
	Items      *items.Service
	Projects   *projects.Service
	Workspaces *workspaces.Service
	Bus        *events.Bus
	Logger     *slog.Logger
}

// Registry holds the loaded plugins.
type Registry struct {
	deps    Deps
	plugins map[string]*loaded
	order   []string
}

// loaded is one running plugin plus everything it registered.
type loaded struct {
	plugin   sdk.Plugin
	manifest *sdk.Manifest
	mux      *http.ServeMux
	mu       sync.RWMutex
	handlers map[string][]sdk.EventHandler
	logger   *slog.Logger
	problems []string // undeclared access, handler errors and panics (kept for tests and ops)
}

// problem records something a plugin did wrong. The newest 200 are kept.
func (l *loaded) problem(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	l.logger.Warn("plugin problem", "detail", msg)
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.problems) >= 200 {
		l.problems = l.problems[1:]
	}
	l.problems = append(l.problems, msg)
}

// Problems returns what plugin id did wrong since start-up: calls its manifest
// does not declare, event handler errors and panics, and route panics.
func (r *Registry) Problems(id string) []string {
	if r == nil {
		return nil
	}
	l, ok := r.plugins[id]
	if !ok {
		return nil
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	return append([]string(nil), l.problems...)
}

// IDs returns the loaded plugin IDs in load order.
func (r *Registry) IDs() []string {
	if r == nil {
		return nil
	}
	return append([]string(nil), r.order...)
}

// Manifest returns the manifest of loaded plugin id, or nil.
func (r *Registry) Manifest(id string) *sdk.Manifest {
	if r == nil || r.plugins[id] == nil {
		return nil
	}
	return r.plugins[id].manifest
}

// Load builds and initialises the plugins listed in enabled (by ID), in order.
// Unknown IDs and plugins that fail validation or Init are logged and skipped,
// so a bad plugin never stops Slate from starting.
func Load(ctx context.Context, enabled []string, deps Deps) *Registry {
	if deps.Logger == nil {
		deps.Logger = slog.Default()
	}
	r := &Registry{deps: deps, plugins: map[string]*loaded{}}
	available := Available()
	for _, id := range enabled {
		factory, ok := available[id]
		if !ok {
			deps.Logger.Warn("plugin not compiled into this build", "plugin", id)
			continue
		}
		if _, dup := r.plugins[id]; dup {
			continue
		}
		l, err := r.load(ctx, factory())
		if err != nil {
			deps.Logger.Error("plugin disabled", "plugin", id, "err", err)
			continue
		}
		r.plugins[id] = l
		r.order = append(r.order, id)
		deps.Logger.Info("plugin loaded", "plugin", id, "version", l.manifest.Version)
	}
	if len(r.plugins) > 0 {
		deps.Bus.Subscribe(r.dispatch)
	}
	return r
}

func (r *Registry) load(ctx context.Context, p sdk.Plugin) (*loaded, error) {
	m, err := sdk.ParseManifest(p.Manifest())
	if err != nil {
		return nil, err
	}
	if m.ID != p.ID() || m.Version != p.Version() || m.SDKVersion != p.SDKVersion() {
		return nil, fmt.Errorf("plugin.json (id %s, version %s, sdk %s) does not match the plugin (id %s, version %s, sdk %s)",
			m.ID, m.Version, m.SDKVersion, p.ID(), p.Version(), p.SDKVersion())
	}
	if err := sdk.CheckSDKCompatible(p.SDKVersion()); err != nil {
		return nil, err
	}
	l := &loaded{
		plugin: p, manifest: m, mux: http.NewServeMux(),
		handlers: map[string][]sdk.EventHandler{},
		logger:   r.deps.Logger.With("plugin", m.ID),
	}
	initCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := p.Init(initCtx, &host{l: l, deps: r.deps}); err != nil {
		return nil, fmt.Errorf("init: %w", err)
	}
	return l, nil
}

// Enabled reports whether any plugin is loaded.
func (r *Registry) Enabled() bool { return r != nil && len(r.plugins) > 0 }

// Shutdown calls every plugin's Shutdown, in reverse load order.
func (r *Registry) Shutdown(ctx context.Context) {
	if r == nil {
		return
	}
	for i := len(r.order) - 1; i >= 0; i-- {
		l := r.plugins[r.order[i]]
		if err := l.plugin.Shutdown(ctx); err != nil {
			l.logger.Error("plugin shutdown failed", "err", err)
		}
	}
}

// dispatch delivers one event to every plugin subscribed to its type. Each
// handler runs with a system caller for the event's workspace and a timeout;
// errors and panics are logged and never reach the core.
func (r *Registry) dispatch(e sdk.Event) {
	for _, id := range r.order {
		l := r.plugins[id]
		l.mu.RLock()
		hs := l.handlers[e.Type]
		l.mu.RUnlock()
		for _, h := range hs {
			r.runHandler(l, h, e)
		}
	}
}

func (r *Registry) runHandler(l *loaded, h sdk.EventHandler, e sdk.Event) {
	defer func() {
		if rec := recover(); rec != nil {
			l.problem("%s handler panicked: %v", e.Type, rec)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), handlerTimeout)
	defer cancel()
	ctx, err := systemContext(ctx, l.manifest.ID, e.WorkspaceID)
	if err != nil {
		l.logger.Error("bad event workspace", "event", e.Type, "err", err)
		return
	}
	if err := h(ctx, e); err != nil {
		l.problem("%s handler failed: %v", e.Type, err)
	}
}
