// Package sdktest is an in-memory implementation of slatesdk.Host for unit
// tests. It enforces the plugin manifest the same way Slate does: undeclared
// scopes, events and routes are refused.
package sdktest

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"time"

	sdk "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"
)

// Host is an in-memory Host. Create one with [New]; seed data with the Add*
// methods; drive the plugin with [Host.Fire] and [Host.Do].
type Host struct {
	mu       sync.Mutex
	manifest *sdk.Manifest
	logger   *slog.Logger
	items    map[string]map[string]sdk.Item // ws → key → item
	projects map[string]map[string]sdk.Project
	members  map[string][]sdk.Member
	kv       map[string]map[string][]byte // ws → key → value
	settings map[string]map[string]any
	handlers map[string][]sdk.EventHandler
	mux      *http.ServeMux
	routes   int
}

// New builds a Host for the plugin described by manifest (raw plugin.json).
func New(manifest []byte) (*Host, error) {
	m, err := sdk.ParseManifest(manifest)
	if err != nil {
		return nil, err
	}
	return &Host{
		manifest: m,
		logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		items:    map[string]map[string]sdk.Item{},
		projects: map[string]map[string]sdk.Project{},
		members:  map[string][]sdk.Member{},
		kv:       map[string]map[string][]byte{},
		settings: map[string]map[string]any{},
		handlers: map[string][]sdk.EventHandler{},
		mux:      http.NewServeMux(),
	}, nil
}

// Manifest returns the parsed manifest.
func (h *Host) Manifest() *sdk.Manifest { return h.manifest }

// SetLogger replaces the default (discarding) logger.
func (h *Host) SetLogger(l *slog.Logger) { h.logger = l }

// AddProject adds a project to workspace ws.
func (h *Host) AddProject(ws string, p sdk.Project) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.projects[ws] == nil {
		h.projects[ws] = map[string]sdk.Project{}
	}
	if p.Status == "" {
		p.Status = "active"
	}
	h.projects[ws][p.Key] = p
}

// AddItem adds or replaces an item in workspace ws.
func (h *Host) AddItem(ws string, it sdk.Item) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.items[ws] == nil {
		h.items[ws] = map[string]sdk.Item{}
	}
	if it.CreatedAt.IsZero() {
		it.CreatedAt = time.Now().UTC()
	}
	it.UpdatedAt = time.Now().UTC()
	h.items[ws][it.Key] = it
}

// AddMember adds a member to workspace ws.
func (h *Host) AddMember(ws string, m sdk.Member) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.members[ws] = append(h.members[ws], m)
}

// SetSettings sets the admin settings for workspace ws.
func (h *Host) SetSettings(ws string, values map[string]any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.settings[ws] = values
}

// Reset removes all data, storage and settings (handlers and routes stay).
func (h *Host) Reset() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.items = map[string]map[string]sdk.Item{}
	h.projects = map[string]map[string]sdk.Project{}
	h.members = map[string][]sdk.Member{}
	h.kv = map[string]map[string][]byte{}
	h.settings = map[string]map[string]any{}
}

// StorageKeys returns the stored keys for ws, sorted (useful in assertions).
func (h *Host) StorageKeys(ws string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []string
	for k := range h.kv[ws] {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// SetStatus changes an item's status and fires item.status_changed (and
// item.updated) exactly as Slate would after a commit.
func (h *Host) SetStatus(ws, key, status string) error {
	h.mu.Lock()
	it, ok := h.items[ws][key]
	if !ok {
		h.mu.Unlock()
		return sdk.ErrNotFound
	}
	from := it.Status
	it.Status, it.UpdatedAt = status, time.Now().UTC()
	h.items[ws][key] = it
	h.mu.Unlock()
	if from == status {
		return nil
	}
	ev, _ := sdk.NewEvent(sdk.EventItemUpdated, ws, sdk.ItemEventData{ItemKey: key, ProjectKey: it.ProjectKey, Title: it.Title, Status: status, Fields: []string{"status"}})
	if err := h.Fire(ev); err != nil {
		return err
	}
	ev, _ = sdk.NewEvent(sdk.EventItemStatusChanged, ws, sdk.StatusChangedData{ItemKey: key, ProjectKey: it.ProjectKey, From: from, To: status})
	return h.Fire(ev)
}

// Fire delivers e synchronously to every subscribed handler, with a system
// caller for e.WorkspaceID. It returns the first handler error.
func (h *Host) Fire(e sdk.Event) error {
	h.mu.Lock()
	hs := append([]sdk.EventHandler(nil), h.handlers[e.Type]...)
	h.mu.Unlock()
	ctx := sdk.WithCaller(context.Background(), sdk.Caller{WorkspaceID: e.WorkspaceID, Role: sdk.RoleAdmin, System: true, Name: "plugin:" + h.manifest.ID})
	for _, fn := range hs {
		if err := fn(ctx, e); err != nil {
			return err
		}
	}
	return nil
}

// Subscribers returns how many handlers are subscribed to eventType.
func (h *Host) Subscribers(eventType string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.handlers[eventType])
}

// Do sends an HTTP request to the plugin's routes as caller and returns the
// recorded response. path is relative to the plugin prefix, e.g. "/items/A-1".
func (h *Host) Do(caller sdk.Caller, method, path string, body io.Reader) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, body)
	req = req.WithContext(sdk.WithCaller(req.Context(), caller))
	rec := httptest.NewRecorder()
	h.Handler().ServeHTTP(rec, req)
	return rec
}

// Handler returns the plugin's routes as an http.Handler (paths relative to
// the plugin prefix). Requests must carry a caller (see sdk.WithCaller).
func (h *Host) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := sdk.CallerFrom(r.Context()); !ok {
			sdk.WriteError(w, http.StatusUnauthorized, "unauthorized", "sign in first")
			return
		}
		h.mux.ServeHTTP(w, r)
	})
}

// RouteCount returns how many routes the plugin registered.
func (h *Host) RouteCount() int { h.mu.Lock(); defer h.mu.Unlock(); return h.routes }

// --- slatesdk.Host ---

func (h *Host) Items() sdk.ItemReader       { return itemReader{h} }
func (h *Host) Projects() sdk.ProjectReader { return projectReader{h} }
func (h *Host) Members() sdk.MemberReader   { return memberReader{h} }
func (h *Host) Events() sdk.EventBus        { return eventBus{h} }
func (h *Host) Storage() sdk.Storage        { return storage{h} }
func (h *Host) Routes() sdk.Router          { return router{h} }
func (h *Host) Settings() sdk.Settings      { return settings{h} }
func (h *Host) Logger() *slog.Logger        { return h.logger.With("plugin", h.manifest.ID) }

func (h *Host) need(scope string) error {
	if !h.manifest.HasScope(scope) {
		return fmt.Errorf("%w: scope %q", sdk.ErrNotDeclared, scope)
	}
	return nil
}

func workspace(ctx context.Context) (string, error) {
	c, ok := sdk.CallerFrom(ctx)
	if !ok || c.WorkspaceID == "" {
		return "", sdk.ErrNoWorkspace
	}
	return c.WorkspaceID, nil
}

type itemReader struct{ h *Host }

func (r itemReader) Get(ctx context.Context, key string) (*sdk.Item, error) {
	if err := r.h.need(sdk.ScopeItemsRead); err != nil {
		return nil, err
	}
	ws, err := workspace(ctx)
	if err != nil {
		return nil, err
	}
	r.h.mu.Lock()
	defer r.h.mu.Unlock()
	it, ok := r.h.items[ws][key]
	if !ok {
		return nil, sdk.ErrNotFound
	}
	return &it, nil
}

func (r itemReader) List(ctx context.Context, q sdk.ItemQuery) ([]sdk.Item, error) {
	if err := r.h.need(sdk.ScopeItemsRead); err != nil {
		return nil, err
	}
	ws, err := workspace(ctx)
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
	r.h.mu.Lock()
	defer r.h.mu.Unlock()
	var out []sdk.Item
	for _, it := range r.h.items[ws] {
		if q.ProjectKey != "" && it.ProjectKey != q.ProjectKey {
			continue
		}
		if len(q.Statuses) > 0 && !in(q.Statuses, it.Status) {
			continue
		}
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].Key > out[j].Key
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

type projectReader struct{ h *Host }

func (r projectReader) Get(ctx context.Context, key string) (*sdk.Project, error) {
	if err := r.h.need(sdk.ScopeProjectsRead); err != nil {
		return nil, err
	}
	ws, err := workspace(ctx)
	if err != nil {
		return nil, err
	}
	r.h.mu.Lock()
	defer r.h.mu.Unlock()
	p, ok := r.h.projects[ws][key]
	if !ok {
		return nil, sdk.ErrNotFound
	}
	return &p, nil
}

func (r projectReader) List(ctx context.Context) ([]sdk.Project, error) {
	if err := r.h.need(sdk.ScopeProjectsRead); err != nil {
		return nil, err
	}
	ws, err := workspace(ctx)
	if err != nil {
		return nil, err
	}
	r.h.mu.Lock()
	defer r.h.mu.Unlock()
	var out []sdk.Project
	for _, p := range r.h.projects[ws] {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

type memberReader struct{ h *Host }

func (r memberReader) List(ctx context.Context) ([]sdk.Member, error) {
	if err := r.h.need(sdk.ScopeMembersRead); err != nil {
		return nil, err
	}
	ws, err := workspace(ctx)
	if err != nil {
		return nil, err
	}
	r.h.mu.Lock()
	defer r.h.mu.Unlock()
	return append([]sdk.Member(nil), r.h.members[ws]...), nil
}

type eventBus struct{ h *Host }

func (b eventBus) Subscribe(eventType string, fn sdk.EventHandler) error {
	if !b.h.manifest.HasEvent(eventType) {
		return fmt.Errorf("%w: event %q", sdk.ErrNotDeclared, eventType)
	}
	b.h.mu.Lock()
	defer b.h.mu.Unlock()
	b.h.handlers[eventType] = append(b.h.handlers[eventType], fn)
	return nil
}

const (
	maxKey   = 200
	maxValue = 64 << 10
)

type storage struct{ h *Host }

func (s storage) ws(ctx context.Context) (string, error) {
	if err := s.h.need(sdk.ScopeStorage); err != nil {
		return "", err
	}
	return workspace(ctx)
}

func (s storage) Get(ctx context.Context, key string) ([]byte, bool, error) {
	ws, err := s.ws(ctx)
	if err != nil {
		return nil, false, err
	}
	s.h.mu.Lock()
	defer s.h.mu.Unlock()
	v, ok := s.h.kv[ws][key]
	return append([]byte(nil), v...), ok, nil
}

func (s storage) Set(ctx context.Context, key string, value []byte) error {
	ws, err := s.ws(ctx)
	if err != nil {
		return err
	}
	if key == "" || len(key) > maxKey || len(value) > maxValue {
		return sdk.ErrTooLarge
	}
	s.h.mu.Lock()
	defer s.h.mu.Unlock()
	if s.h.kv[ws] == nil {
		s.h.kv[ws] = map[string][]byte{}
	}
	s.h.kv[ws][key] = append([]byte(nil), value...)
	return nil
}

func (s storage) Delete(ctx context.Context, key string) error {
	ws, err := s.ws(ctx)
	if err != nil {
		return err
	}
	s.h.mu.Lock()
	defer s.h.mu.Unlock()
	delete(s.h.kv[ws], key)
	return nil
}

func (s storage) List(ctx context.Context, prefix string) ([]sdk.KV, error) {
	ws, err := s.ws(ctx)
	if err != nil {
		return nil, err
	}
	s.h.mu.Lock()
	defer s.h.mu.Unlock()
	var out []sdk.KV
	for k, v := range s.h.kv[ws] {
		if strings.HasPrefix(k, prefix) {
			out = append(out, sdk.KV{Key: k, Value: append([]byte(nil), v...)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

type router struct{ h *Host }

func (r router) Handle(method, pattern string, fn http.HandlerFunc) error {
	if !r.h.manifest.HasRoute(method, pattern) {
		return fmt.Errorf("%w: route %s %s", sdk.ErrNotDeclared, method, pattern)
	}
	r.h.mu.Lock()
	defer r.h.mu.Unlock()
	r.h.mux.HandleFunc(method+" "+pattern, fn)
	r.h.routes++
	return nil
}

type settings struct{ h *Host }

func (s settings) Get(ctx context.Context) (map[string]any, error) {
	if err := s.h.need(sdk.ScopeSettingsRead); err != nil {
		return nil, err
	}
	ws, err := workspace(ctx)
	if err != nil {
		return nil, err
	}
	s.h.mu.Lock()
	defer s.h.mu.Unlock()
	out := map[string]any{}
	for _, f := range s.h.manifest.Settings {
		if f.Default != nil {
			out[f.Key] = f.Default
		}
	}
	for k, v := range s.h.settings[ws] {
		out[k] = v
	}
	return out, nil
}

func in(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

var _ sdk.Host = (*Host)(nil)
