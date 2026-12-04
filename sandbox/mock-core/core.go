package mockcore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	sdk "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"
)

// Core is the in-memory mock of Slate's core. It is safe for concurrent use.
type Core struct {
	mu       sync.RWMutex
	seed     *Dataset
	data     *Dataset
	plugins  map[string]*pluginHost
	order    []string
	kv       map[string]map[string]map[string][]byte // plugin → workspace → key → value
	settings map[string]map[string]map[string]any    // plugin → workspace → values
	calls    []Call
	nextID   int
	logger   *slog.Logger
	now      func() time.Time
}

// Call records one Host call a plugin made. Contract tests use it.
type Call struct {
	Plugin string
	Method string // e.g. "Items.Get", "Storage.Set", "Routes.Handle"
	Detail string
	Err    error
}

// Option configures a Core.
type Option func(*Core)

// WithSeed uses d instead of DefaultSeed().
func WithSeed(d *Dataset) Option { return func(c *Core) { c.seed = d } }

// WithLogger sets the logger (default: discard).
func WithLogger(l *slog.Logger) Option { return func(c *Core) { c.logger = l } }

// WithClock sets the clock used for new data and events.
func WithClock(now func() time.Time) Option { return func(c *Core) { c.now = now } }

// New builds a Core loaded with the seed.
func New(opts ...Option) *Core {
	c := &Core{
		seed:     DefaultSeed(),
		plugins:  map[string]*pluginHost{},
		kv:       map[string]map[string]map[string][]byte{},
		settings: map[string]map[string]map[string]any{},
		logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		now:      func() time.Time { return time.Now().UTC() },
	}
	for _, o := range opts {
		o(c)
	}
	c.data = c.seed.clone()
	return c
}

// Reset restores the seed data and clears plugin storage and settings.
// Registered plugins stay registered.
func (c *Core) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data = c.seed.clone()
	c.kv = map[string]map[string]map[string][]byte{}
	c.settings = map[string]map[string]map[string]any{}
	c.calls = nil
}

// Data returns a copy of the current dataset.
func (c *Core) Data() *Dataset {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.data.clone()
}

// Calls returns every Host call recorded for plugin (all plugins if empty).
func (c *Core) Calls(plugin string) []Call {
	c.mu.RLock()
	defer c.mu.RUnlock()
	var out []Call
	for _, call := range c.calls {
		if plugin == "" || call.Plugin == plugin {
			out = append(out, call)
		}
	}
	return out
}

// Violations returns the calls plugin made to scopes, events or routes its
// manifest does not declare. A well-behaved plugin has none.
func (c *Core) Violations(plugin string) []Call {
	var out []Call
	for _, call := range c.Calls(plugin) {
		if errors.Is(call.Err, sdk.ErrNotDeclared) {
			out = append(out, call)
		}
	}
	return out
}

func (c *Core) record(plugin, method, detail string, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.calls) < 100000 {
		c.calls = append(c.calls, Call{Plugin: plugin, Method: method, Detail: detail, Err: err})
	}
}

// --- plugins ---

type pluginHost struct {
	core     *Core
	plugin   sdk.Plugin
	manifest *sdk.Manifest
	mux      *http.ServeMux
	routes   map[string]bool // "METHOD /pattern"
	handlers map[string][]sdk.EventHandler
	errs     []error // event handler errors and panics
}

// Register validates p's manifest the way Slate does and calls p.Init.
func (c *Core) Register(p sdk.Plugin) error {
	m, err := sdk.ParseManifest(p.Manifest())
	if err != nil {
		return err
	}
	if m.ID != p.ID() || m.Version != p.Version() || m.SDKVersion != p.SDKVersion() {
		return fmt.Errorf("plugin.json (id %s, version %s, sdk %s) does not match the plugin (id %s, version %s, sdk %s)",
			m.ID, m.Version, m.SDKVersion, p.ID(), p.Version(), p.SDKVersion())
	}
	if err := sdk.CheckSDKCompatible(p.SDKVersion()); err != nil {
		return err
	}
	c.mu.Lock()
	if _, dup := c.plugins[m.ID]; dup {
		c.mu.Unlock()
		return fmt.Errorf("plugin %q is already registered", m.ID)
	}
	h := &pluginHost{core: c, plugin: p, manifest: m, mux: http.NewServeMux(), routes: map[string]bool{}, handlers: map[string][]sdk.EventHandler{}}
	c.plugins[m.ID] = h
	c.order = append(c.order, m.ID)
	c.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := p.Init(ctx, h); err != nil {
		c.mu.Lock()
		delete(c.plugins, m.ID)
		c.order = c.order[:len(c.order)-1]
		c.mu.Unlock()
		return fmt.Errorf("init %s: %w", m.ID, err)
	}
	return nil
}

// Plugins returns the registered plugin manifests, in registration order.
func (c *Core) Plugins() []*sdk.Manifest {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]*sdk.Manifest, 0, len(c.order))
	for _, id := range c.order {
		out = append(out, c.plugins[id].manifest)
	}
	return out
}

// RegisteredRoutes returns "METHOD /pattern" for every route plugin registered.
func (c *Core) RegisteredRoutes(plugin string) []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	h, ok := c.plugins[plugin]
	if !ok {
		return nil
	}
	var out []string
	for r := range h.routes {
		out = append(out, r)
	}
	sort.Strings(out)
	return out
}

// Subscriptions returns the event types plugin subscribed to.
func (c *Core) Subscriptions(plugin string) []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	h, ok := c.plugins[plugin]
	if !ok {
		return nil
	}
	var out []string
	for t := range h.handlers {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// HandlerErrors returns errors and panics from plugin's event handlers.
func (c *Core) HandlerErrors(plugin string) []error {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if h, ok := c.plugins[plugin]; ok {
		return append([]error(nil), h.errs...)
	}
	return nil
}

// Shutdown calls every plugin's Shutdown in reverse order and returns the errors.
func (c *Core) Shutdown(ctx context.Context) []error {
	c.mu.RLock()
	order := append([]string(nil), c.order...)
	c.mu.RUnlock()
	var errs []error
	for i := len(order) - 1; i >= 0; i-- {
		c.mu.RLock()
		h := c.plugins[order[i]]
		c.mu.RUnlock()
		if err := h.plugin.Shutdown(ctx); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", order[i], err))
		}
	}
	return errs
}

// --- identity and permissions ---

type actorKey struct{}

// actor is who a Host call runs as. It is private, so plugins cannot forge it.
type actor struct {
	userID, name, workspaceID, role string
	system                          bool
}

func (a actor) isAdmin() bool { return a.system || a.role == sdk.RoleOwner || a.role == sdk.RoleAdmin }

// RequestContext returns ctx carrying userID acting in workspaceID, as Slate
// does before calling a plugin route. It fails if the user is not a member.
func (c *Core) RequestContext(ctx context.Context, workspaceID, userID string) (context.Context, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	ws := c.workspace(workspaceID)
	if ws == nil {
		return nil, sdk.ErrNotFound
	}
	role := roleIn(ws, userID)
	if role == "" {
		return nil, sdk.ErrForbidden
	}
	u := c.user(userID)
	a := actor{userID: userID, name: u.Name, workspaceID: ws.ID, role: role}
	ctx = context.WithValue(ctx, actorKey{}, a)
	return sdk.WithCaller(ctx, sdk.Caller{UserID: userID, Name: u.Name, WorkspaceID: ws.ID, Role: role}), nil
}

// SystemContext returns ctx for an event handler in workspaceID.
func (c *Core) SystemContext(ctx context.Context, pluginID, workspaceID string) context.Context {
	a := actor{name: "plugin:" + pluginID, workspaceID: workspaceID, role: sdk.RoleAdmin, system: true}
	ctx = context.WithValue(ctx, actorKey{}, a)
	return sdk.WithCaller(ctx, sdk.Caller{Name: a.name, WorkspaceID: workspaceID, Role: sdk.RoleAdmin, System: true})
}

func actorFrom(ctx context.Context) (actor, error) {
	a, ok := ctx.Value(actorKey{}).(actor)
	if !ok {
		return actor{}, sdk.ErrNoWorkspace
	}
	return a, nil
}

// caller lock must be held.
func (c *Core) workspace(idOrSlug string) *Workspace {
	for i := range c.data.Workspaces {
		w := &c.data.Workspaces[i]
		if w.ID == idOrSlug || w.Slug == idOrSlug {
			return w
		}
	}
	return nil
}

func (c *Core) user(id string) User {
	for _, u := range c.data.Users {
		if u.ID == id {
			return u
		}
	}
	return User{ID: id}
}

func roleIn(ws *Workspace, userID string) string {
	for _, m := range ws.Members {
		if m.UserID == userID {
			return m.Role
		}
	}
	return ""
}

// canSee reports whether a can see project p (Slate's rule: admins see all;
// private projects only for their members; guests only projects they are on).
func canSee(a actor, p Project) bool {
	if p.WorkspaceID != a.workspaceID {
		return false
	}
	if a.isAdmin() {
		return true
	}
	if !p.Private && a.role != sdk.RoleGuest {
		return true
	}
	for _, id := range p.MemberIDs {
		if id == a.userID {
			return true
		}
	}
	return false
}

func (c *Core) project(ws, key string) (Project, bool) {
	for _, p := range c.data.Projects {
		if p.WorkspaceID == ws && strings.EqualFold(p.Key, key) {
			return p, true
		}
	}
	return Project{}, false
}

func (c *Core) toSDKItem(it Item) sdk.Item {
	out := sdk.Item{
		ID: it.ID, Key: it.Key, ProjectKey: it.ProjectKey, Kind: it.Kind, Title: it.Title, Status: it.Status,
		Priority: it.Priority, Points: it.Points, AssigneeID: it.AssigneeID, ParentKey: it.ParentKey,
		SprintID: it.SprintID, DueDate: it.DueDate, DoneAt: it.DoneAt, CreatedAt: it.CreatedAt, UpdatedAt: it.UpdatedAt,
	}
	if it.AssigneeID != "" {
		out.AssigneeName = c.user(it.AssigneeID).Name
	}
	return out
}

func (c *Core) newID(prefix string) string {
	c.nextID++
	return fmt.Sprintf("%s-new-%d", prefix, c.nextID)
}
