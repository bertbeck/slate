package mockcore

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"

	sdk "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"
)

// pluginHost implements sdk.Host for one plugin, enforcing its manifest.

func (h *pluginHost) id() string { return h.manifest.ID }

func (h *pluginHost) need(method, scope string) error {
	if h.manifest.HasScope(scope) {
		return nil
	}
	err := fmt.Errorf("%w: scope %q", sdk.ErrNotDeclared, scope)
	h.core.record(h.id(), method, scope, err)
	return err
}

func (h *pluginHost) Items() sdk.ItemReader       { return itemReader{h} }
func (h *pluginHost) Projects() sdk.ProjectReader { return projectReader{h} }
func (h *pluginHost) Members() sdk.MemberReader   { return memberReader{h} }
func (h *pluginHost) Events() sdk.EventBus        { return eventBus{h} }
func (h *pluginHost) Storage() sdk.Storage        { return storage{h} }
func (h *pluginHost) Routes() sdk.Router          { return router{h} }
func (h *pluginHost) Settings() sdk.Settings      { return settings{h} }
func (h *pluginHost) Logger() *slog.Logger        { return h.core.logger.With("plugin", h.id()) }

type itemReader struct{ h *pluginHost }

func (r itemReader) Get(ctx context.Context, key string) (*sdk.Item, error) {
	if err := r.h.need("Items.Get", sdk.ScopeItemsRead); err != nil {
		return nil, err
	}
	a, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	c := r.h.core
	c.mu.RLock()
	defer c.mu.RUnlock()
	for _, it := range c.data.Items {
		if it.WorkspaceID == a.workspaceID && strings.EqualFold(it.Key, key) {
			if p, ok := c.project(a.workspaceID, it.ProjectKey); ok && canSee(a, p) {
				out := c.toSDKItem(it)
				return &out, nil
			}
			break
		}
	}
	return nil, sdk.ErrNotFound
}

func (r itemReader) List(ctx context.Context, q sdk.ItemQuery) ([]sdk.Item, error) {
	if err := r.h.need("Items.List", sdk.ScopeItemsRead); err != nil {
		return nil, err
	}
	a, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	c := r.h.core
	c.mu.RLock()
	defer c.mu.RUnlock()
	if q.ProjectKey != "" {
		p, ok := c.project(a.workspaceID, q.ProjectKey)
		if !ok || !canSee(a, p) {
			return nil, sdk.ErrNotFound
		}
	}
	var out []sdk.Item
	for _, it := range c.data.Items {
		if it.WorkspaceID != a.workspaceID || (q.ProjectKey != "" && !strings.EqualFold(it.ProjectKey, q.ProjectKey)) {
			continue
		}
		if len(q.Statuses) > 0 && !contains(q.Statuses, it.Status) {
			continue
		}
		if p, ok := c.project(a.workspaceID, it.ProjectKey); !ok || !canSee(a, p) {
			continue
		}
		out = append(out, c.toSDKItem(it))
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

type projectReader struct{ h *pluginHost }

func (r projectReader) Get(ctx context.Context, key string) (*sdk.Project, error) {
	if err := r.h.need("Projects.Get", sdk.ScopeProjectsRead); err != nil {
		return nil, err
	}
	a, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	c := r.h.core
	c.mu.RLock()
	defer c.mu.RUnlock()
	p, ok := c.project(a.workspaceID, key)
	if !ok || !canSee(a, p) {
		return nil, sdk.ErrNotFound
	}
	return &sdk.Project{ID: p.ID, Key: p.Key, Name: p.Name, Status: p.Status}, nil
}

func (r projectReader) List(ctx context.Context) ([]sdk.Project, error) {
	if err := r.h.need("Projects.List", sdk.ScopeProjectsRead); err != nil {
		return nil, err
	}
	a, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	c := r.h.core
	c.mu.RLock()
	defer c.mu.RUnlock()
	var out []sdk.Project
	for _, p := range c.data.Projects {
		if canSee(a, p) && p.Status != "archived" {
			out = append(out, sdk.Project{ID: p.ID, Key: p.Key, Name: p.Name, Status: p.Status})
		}
	}
	return out, nil
}

type memberReader struct{ h *pluginHost }

func (r memberReader) List(ctx context.Context) ([]sdk.Member, error) {
	if err := r.h.need("Members.List", sdk.ScopeMembersRead); err != nil {
		return nil, err
	}
	a, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	if !a.system && a.role == sdk.RoleGuest {
		return nil, sdk.ErrForbidden
	}
	c := r.h.core
	c.mu.RLock()
	defer c.mu.RUnlock()
	ws := c.workspace(a.workspaceID)
	if ws == nil {
		return nil, sdk.ErrNotFound
	}
	out := make([]sdk.Member, 0, len(ws.Members))
	for _, m := range ws.Members {
		out = append(out, sdk.Member{UserID: m.UserID, Name: c.user(m.UserID).Name, Role: m.Role})
	}
	return out, nil
}

type eventBus struct{ h *pluginHost }

func (b eventBus) Subscribe(eventType string, fn sdk.EventHandler) error {
	if !b.h.manifest.HasEvent(eventType) {
		err := fmt.Errorf("%w: event %q", sdk.ErrNotDeclared, eventType)
		b.h.core.record(b.h.id(), "Events.Subscribe", eventType, err)
		return err
	}
	b.h.core.mu.Lock()
	b.h.handlers[eventType] = append(b.h.handlers[eventType], fn)
	b.h.core.mu.Unlock()
	b.h.core.record(b.h.id(), "Events.Subscribe", eventType, nil)
	return nil
}

const (
	maxKey   = 200
	maxValue = 64 << 10
)

type storage struct{ h *pluginHost }

func (s storage) ws(ctx context.Context, method string) (string, error) {
	if err := s.h.need(method, sdk.ScopeStorage); err != nil {
		return "", err
	}
	a, err := actorFrom(ctx)
	if err != nil {
		return "", err
	}
	return a.workspaceID, nil
}

func (s storage) bucket(ws string) map[string][]byte {
	c := s.h.core
	if c.kv[s.h.id()] == nil {
		c.kv[s.h.id()] = map[string]map[string][]byte{}
	}
	if c.kv[s.h.id()][ws] == nil {
		c.kv[s.h.id()][ws] = map[string][]byte{}
	}
	return c.kv[s.h.id()][ws]
}

func (s storage) Get(ctx context.Context, key string) ([]byte, bool, error) {
	ws, err := s.ws(ctx, "Storage.Get")
	if err != nil {
		return nil, false, err
	}
	c := s.h.core
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := s.bucket(ws)[key]
	return append([]byte(nil), v...), ok, nil
}

func (s storage) Set(ctx context.Context, key string, value []byte) error {
	ws, err := s.ws(ctx, "Storage.Set")
	if err != nil {
		return err
	}
	if key == "" || len(key) > maxKey || len(value) > maxValue {
		return sdk.ErrTooLarge
	}
	c := s.h.core
	c.mu.Lock()
	defer c.mu.Unlock()
	s.bucket(ws)[key] = append([]byte(nil), value...)
	return nil
}

func (s storage) Delete(ctx context.Context, key string) error {
	ws, err := s.ws(ctx, "Storage.Delete")
	if err != nil {
		return err
	}
	c := s.h.core
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(s.bucket(ws), key)
	return nil
}

func (s storage) List(ctx context.Context, prefix string) ([]sdk.KV, error) {
	ws, err := s.ws(ctx, "Storage.List")
	if err != nil {
		return nil, err
	}
	c := s.h.core
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []sdk.KV
	for k, v := range s.bucket(ws) {
		if strings.HasPrefix(k, prefix) {
			out = append(out, sdk.KV{Key: k, Value: append([]byte(nil), v...)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

type router struct{ h *pluginHost }

func (r router) Handle(method, pattern string, fn http.HandlerFunc) error {
	detail := method + " " + pattern
	if !r.h.manifest.HasRoute(method, pattern) {
		err := fmt.Errorf("%w: route %s", sdk.ErrNotDeclared, detail)
		r.h.core.record(r.h.id(), "Routes.Handle", detail, err)
		return err
	}
	r.h.core.mu.Lock()
	r.h.mux.HandleFunc(detail, fn)
	r.h.routes[detail] = true
	r.h.core.mu.Unlock()
	r.h.core.record(r.h.id(), "Routes.Handle", detail, nil)
	return nil
}

type settings struct{ h *pluginHost }

func (s settings) Get(ctx context.Context) (map[string]any, error) {
	if err := s.h.need("Settings.Get", sdk.ScopeSettingsRead); err != nil {
		return nil, err
	}
	a, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	return s.h.core.settingsFor(s.h.manifest, a.workspaceID), nil
}

// settingsFor merges stored values over manifest defaults.
func (c *Core) settingsFor(m *sdk.Manifest, ws string) map[string]any {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := map[string]any{}
	for _, f := range m.Settings {
		if f.Default != nil {
			out[f.Key] = f.Default
		}
	}
	for k, v := range c.settings[m.ID][ws] {
		out[k] = v
	}
	return out
}

// SetSettings stores admin settings for a plugin in a workspace (no validation;
// the HTTP API validates). Tests use it directly.
func (c *Core) SetSettings(pluginID, workspaceID string, values map[string]any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.settings[pluginID] == nil {
		c.settings[pluginID] = map[string]map[string]any{}
	}
	if c.settings[pluginID][workspaceID] == nil {
		c.settings[pluginID][workspaceID] = map[string]any{}
	}
	for k, v := range values {
		c.settings[pluginID][workspaceID][k] = v
	}
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

var _ sdk.Host = (*pluginHost)(nil)
