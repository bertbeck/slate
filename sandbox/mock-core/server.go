package mockcore

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"sort"
	"strings"

	sdk "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"
)

// Handler serves the staging API: the subset of Slate's /api/v1 a plugin and
// its Flutter UI need, plus the plugins' own routes and sandbox controls.
//
// Sign in with "Authorization: Bearer <token>" using a seed user's token
// (GET /_sandbox/users lists them). Every response follows Slate's shapes:
// lists are {"data": [...]}, errors are {"error": {"code", "message"}}.
func (c *Core) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		sdk.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "env": "sandbox"})
	})
	mux.HandleFunc("GET /api/v1/me", c.auth(c.getMe))
	mux.HandleFunc("GET /api/v1/workspaces", c.auth(c.listWorkspaces))
	mux.HandleFunc("GET /api/v1/workspaces/{ws}", c.member(c.getWorkspace))
	mux.HandleFunc("GET /api/v1/workspaces/{ws}/members", c.member(c.listMembers))
	mux.HandleFunc("GET /api/v1/workspaces/{ws}/projects", c.member(c.listProjects))
	mux.HandleFunc("GET /api/v1/workspaces/{ws}/projects/{p}/items", c.member(c.listItems))
	mux.HandleFunc("GET /api/v1/workspaces/{ws}/items/{key}", c.member(c.getItem))
	mux.HandleFunc("PATCH /api/v1/workspaces/{ws}/items/{key}", c.member(c.patchItem))
	mux.HandleFunc("POST /api/v1/workspaces/{ws}/projects/{p}/items", c.member(c.createItem))
	mux.HandleFunc("POST /api/v1/workspaces/{ws}/items/{key}/comments", c.member(c.postComment))
	mux.HandleFunc("GET /api/v1/workspaces/{ws}/sprints", c.member(c.listSprints))
	mux.HandleFunc("POST /api/v1/workspaces/{ws}/sprints/{id}/start", c.member(c.sprintAction(true)))
	mux.HandleFunc("POST /api/v1/workspaces/{ws}/sprints/{id}/close", c.member(c.sprintAction(false)))
	mux.HandleFunc("GET /api/v1/workspaces/{ws}/plugins", c.member(c.listPlugins))
	mux.HandleFunc("/api/v1/workspaces/{ws}/plugins/{pid}/{rest...}", c.member(c.servePlugin))
	// Sandbox controls (no auth: the sandbox only ever runs on a developer machine).
	mux.HandleFunc("GET /_sandbox/users", c.sandboxUsers)
	mux.HandleFunc("POST /_sandbox/reset", c.sandboxReset)
	mux.HandleFunc("POST /_sandbox/events", c.sandboxFire)
	mux.HandleFunc("GET /_sandbox/calls", c.sandboxCalls)
	return cors(mux)
}

// cors allows any origin, so `flutter run -d chrome` can call the sandbox.
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Device-Id")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type userHandler func(w http.ResponseWriter, r *http.Request, u User)
type memberHandler func(w http.ResponseWriter, r *http.Request, a actor)

func (c *Core) auth(h userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		c.mu.RLock()
		var u *User
		for i := range c.data.Users {
			if tok != "" && c.data.Users[i].Token == tok {
				u = &c.data.Users[i]
			}
		}
		c.mu.RUnlock()
		if u == nil {
			sdk.WriteError(w, http.StatusUnauthorized, "unauthorized", "sign in with a sandbox token (GET /_sandbox/users)")
			return
		}
		h(w, r, *u)
	}
}

func (c *Core) member(h memberHandler) http.HandlerFunc {
	return c.auth(func(w http.ResponseWriter, r *http.Request, u User) {
		c.mu.RLock()
		ws := c.workspace(r.PathValue("ws"))
		var a actor
		if ws != nil {
			a = actor{userID: u.ID, name: u.Name, workspaceID: ws.ID, role: roleIn(ws, u.ID)}
		}
		c.mu.RUnlock()
		if ws == nil || a.role == "" {
			sdk.WriteError(w, http.StatusNotFound, "not_found", "workspace not found")
			return
		}
		h(w, r, a)
	})
}

func list(w http.ResponseWriter, data any) {
	sdk.WriteJSON(w, http.StatusOK, map[string]any{"data": data})
}

func (c *Core) getMe(w http.ResponseWriter, _ *http.Request, u User) {
	sdk.WriteJSON(w, http.StatusOK, map[string]any{"id": u.ID, "name": u.Name, "email": u.Email})
}

func (c *Core) listWorkspaces(w http.ResponseWriter, _ *http.Request, u User) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := []map[string]any{}
	for i := range c.data.Workspaces {
		ws := &c.data.Workspaces[i]
		if role := roleIn(ws, u.ID); role != "" {
			out = append(out, map[string]any{"id": ws.ID, "slug": ws.Slug, "name": ws.Name, "role": role})
		}
	}
	list(w, out)
}

func (c *Core) getWorkspace(w http.ResponseWriter, _ *http.Request, a actor) {
	c.mu.RLock()
	ws := c.workspace(a.workspaceID)
	c.mu.RUnlock()
	sdk.WriteJSON(w, http.StatusOK, map[string]any{"id": ws.ID, "slug": ws.Slug, "name": ws.Name, "role": a.role})
}

func (c *Core) listMembers(w http.ResponseWriter, _ *http.Request, a actor) {
	if a.role == sdk.RoleGuest {
		sdk.WriteError(w, http.StatusForbidden, "forbidden", "guests cannot see the member list")
		return
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	ws := c.workspace(a.workspaceID)
	out := []map[string]any{}
	for _, m := range ws.Members {
		u := c.user(m.UserID)
		out = append(out, map[string]any{"user_id": u.ID, "name": u.Name, "email": u.Email, "role": m.Role})
	}
	list(w, out)
}

func (c *Core) listProjects(w http.ResponseWriter, _ *http.Request, a actor) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := []map[string]any{}
	for _, p := range c.data.Projects {
		if canSee(a, p) {
			out = append(out, map[string]any{"id": p.ID, "key": p.Key, "name": p.Name, "status": p.Status, "private": p.Private})
		}
	}
	list(w, out)
}

func (c *Core) itemJSON(it Item) map[string]any {
	s := c.toSDKItem(it)
	out := map[string]any{
		"id": s.ID, "key": s.Key, "project_key": s.ProjectKey, "number": it.Number, "kind": s.Kind, "title": s.Title,
		"description": it.Description, "status": s.Status, "priority": s.Priority, "points": s.Points,
		"parent_key": s.ParentKey, "sprint_id": nilIfEmpty(s.SprintID), "due_date": nilIfEmpty(s.DueDate),
		"done_at": s.DoneAt, "created_at": s.CreatedAt, "updated_at": s.UpdatedAt, "assignee": nil, "reporter": nil,
	}
	if it.AssigneeID != "" {
		out["assignee"] = map[string]any{"id": it.AssigneeID, "name": c.user(it.AssigneeID).Name}
	}
	if it.ReporterID != "" {
		out["reporter"] = map[string]any{"id": it.ReporterID, "name": c.user(it.ReporterID).Name}
	}
	return out
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (c *Core) listItems(w http.ResponseWriter, r *http.Request, a actor) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	p, ok := c.project(a.workspaceID, r.PathValue("p"))
	if !ok || !canSee(a, p) {
		sdk.WriteError(w, http.StatusNotFound, "not_found", "project not found")
		return
	}
	status := r.URL.Query().Get("status")
	var rows []Item
	for _, it := range c.data.Items {
		if it.WorkspaceID == a.workspaceID && it.ProjectKey == p.Key && (status == "" || it.Status == status) {
			rows = append(rows, it)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Number < rows[j].Number })
	out := make([]map[string]any, 0, len(rows))
	for _, it := range rows {
		out = append(out, c.itemJSON(it))
	}
	list(w, out)
}

// findItem returns a visible item; lock must be held.
func (c *Core) findItem(a actor, key string) (Item, bool) {
	for _, it := range c.data.Items {
		if it.WorkspaceID == a.workspaceID && strings.EqualFold(it.Key, key) {
			p, ok := c.project(a.workspaceID, it.ProjectKey)
			return it, ok && canSee(a, p)
		}
	}
	return Item{}, false
}

func (c *Core) getItem(w http.ResponseWriter, r *http.Request, a actor) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	it, ok := c.findItem(a, r.PathValue("key"))
	if !ok {
		sdk.WriteError(w, http.StatusNotFound, "not_found", "item not found")
		return
	}
	item := c.itemJSON(it)
	comments := []map[string]any{}
	for _, cm := range c.data.Comments {
		if cm.WorkspaceID == a.workspaceID && cm.ItemKey == it.Key {
			comments = append(comments, map[string]any{"id": cm.ID, "body": cm.Body, "created_at": cm.CreatedAt,
				"author": map[string]any{"id": cm.AuthorID, "name": c.user(cm.AuthorID).Name}})
		}
	}
	children := []map[string]any{}
	for _, ch := range c.data.Items {
		if ch.WorkspaceID == a.workspaceID && ch.ParentKey == it.Key {
			children = append(children, c.itemJSON(ch))
		}
	}
	item["comments"], item["children"] = comments, children
	sdk.WriteJSON(w, http.StatusOK, map[string]any{"item": item})
}

func canWrite(a actor) bool { return a.isAdmin() || a.role == sdk.RoleMember }

func (c *Core) patchItem(w http.ResponseWriter, r *http.Request, a actor) {
	if !canWrite(a) {
		sdk.WriteError(w, http.StatusForbidden, "forbidden", "guests cannot edit items")
		return
	}
	c.mu.RLock()
	_, ok := c.findItem(a, r.PathValue("key"))
	c.mu.RUnlock()
	if !ok {
		sdk.WriteError(w, http.StatusNotFound, "not_found", "item not found")
		return
	}
	var p ItemPatch
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&p); err != nil {
		sdk.WriteError(w, http.StatusBadRequest, "bad_request", "send a JSON patch")
		return
	}
	it, err := c.UpdateItem(a.workspaceID, a.userID, r.PathValue("key"), p)
	if err != nil {
		sdk.WriteError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	sdk.WriteJSON(w, http.StatusOK, c.itemJSON(it))
}

func (c *Core) createItem(w http.ResponseWriter, r *http.Request, a actor) {
	if !canWrite(a) {
		sdk.WriteError(w, http.StatusForbidden, "forbidden", "guests cannot create items")
		return
	}
	var in struct{ Title, Kind string }
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in); err != nil || strings.TrimSpace(in.Title) == "" {
		sdk.WriteError(w, http.StatusBadRequest, "bad_request", "send {\"title\": \"...\"}")
		return
	}
	c.mu.RLock()
	p, ok := c.project(a.workspaceID, r.PathValue("p"))
	visible := ok && canSee(a, p)
	c.mu.RUnlock()
	if !visible {
		sdk.WriteError(w, http.StatusNotFound, "not_found", "project not found")
		return
	}
	it, err := c.CreateItem(a.workspaceID, a.userID, p.Key, in.Kind, strings.TrimSpace(in.Title))
	if err != nil {
		sdk.WriteHostError(w, err)
		return
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	sdk.WriteJSON(w, http.StatusCreated, c.itemJSON(it))
}

func (c *Core) postComment(w http.ResponseWriter, r *http.Request, a actor) {
	var in struct{ Body string }
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in); err != nil || strings.TrimSpace(in.Body) == "" {
		sdk.WriteError(w, http.StatusBadRequest, "bad_request", "send {\"body\": \"...\"}")
		return
	}
	c.mu.RLock()
	_, ok := c.findItem(a, r.PathValue("key"))
	c.mu.RUnlock()
	if !ok {
		sdk.WriteError(w, http.StatusNotFound, "not_found", "item not found")
		return
	}
	cm, err := c.AddComment(a.workspaceID, a.userID, r.PathValue("key"), strings.TrimSpace(in.Body))
	if err != nil {
		sdk.WriteHostError(w, err)
		return
	}
	sdk.WriteJSON(w, http.StatusCreated, cm)
}

func (c *Core) listSprints(w http.ResponseWriter, _ *http.Request, a actor) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := []Sprint{}
	for _, s := range c.data.Sprints {
		if s.WorkspaceID == a.workspaceID {
			if p, ok := c.project(a.workspaceID, s.ProjectKey); ok && canSee(a, p) {
				out = append(out, s)
			}
		}
	}
	list(w, out)
}

func (c *Core) sprintAction(start bool) memberHandler {
	return func(w http.ResponseWriter, r *http.Request, a actor) {
		if !canWrite(a) {
			sdk.WriteError(w, http.StatusForbidden, "forbidden", "guests cannot change sprints")
			return
		}
		var sp Sprint
		var err error
		if start {
			sp, err = c.StartSprint(a.workspaceID, a.userID, r.PathValue("id"))
		} else {
			sp, err = c.CompleteSprint(a.workspaceID, a.userID, r.PathValue("id"))
		}
		if errors.Is(err, sdk.ErrNotFound) {
			sdk.WriteError(w, http.StatusNotFound, "not_found", "sprint not found")
			return
		}
		if err != nil {
			sdk.WriteError(w, http.StatusConflict, "conflict", err.Error())
			return
		}
		sdk.WriteJSON(w, http.StatusOK, sp)
	}
}

func (c *Core) listPlugins(w http.ResponseWriter, _ *http.Request, _ actor) {
	out := []map[string]any{}
	for _, m := range c.Plugins() {
		ui, settings := m.UI, m.Settings
		if ui == nil {
			ui = []sdk.UISlot{}
		}
		if settings == nil {
			settings = []sdk.Setting{}
		}
		out = append(out, map[string]any{"id": m.ID, "name": m.Name, "version": m.Version, "ui": ui, "settings": settings})
	}
	list(w, out)
}

func (c *Core) servePlugin(w http.ResponseWriter, r *http.Request, a actor) {
	c.mu.RLock()
	h, ok := c.plugins[r.PathValue("pid")]
	c.mu.RUnlock()
	if !ok {
		sdk.WriteError(w, http.StatusNotFound, "not_found", "no such plugin")
		return
	}
	rest := "/" + r.PathValue("rest")
	if rest == "/_settings" {
		c.pluginSettings(w, r, a, h)
		return
	}
	ctx, err := c.RequestContext(r.Context(), a.workspaceID, a.userID)
	if err != nil {
		sdk.WriteHostError(w, err)
		return
	}
	req := r.Clone(ctx)
	req.URL.Path, req.URL.RawPath = rest, ""
	req.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	defer func() {
		if rec := recover(); rec != nil {
			c.mu.Lock()
			h.errs = append(h.errs, errors.New("route panicked: "+rest))
			c.mu.Unlock()
			sdk.WriteError(w, http.StatusInternalServerError, "internal", "plugin error")
		}
	}()
	h.mux.ServeHTTP(w, req)
}

func (c *Core) pluginSettings(w http.ResponseWriter, r *http.Request, a actor, h *pluginHost) {
	switch r.Method {
	case http.MethodGet:
	case http.MethodPut:
		if !a.isAdmin() {
			sdk.WriteError(w, http.StatusForbidden, "forbidden", "only workspace admins can change plugin settings")
			return
		}
		var in map[string]any
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in); err != nil {
			sdk.WriteError(w, http.StatusBadRequest, "bad_request", "send a JSON object of settings")
			return
		}
		clean := map[string]any{}
		for k, v := range in {
			val, err := coerceSetting(h.manifest, k, v)
			if err != "" {
				sdk.WriteError(w, http.StatusBadRequest, "bad_request", err)
				return
			}
			clean[k] = val
		}
		c.SetSettings(h.id(), a.workspaceID, clean)
	default:
		sdk.WriteError(w, http.StatusNotFound, "not_found", "no such endpoint")
		return
	}
	schema := h.manifest.Settings
	if schema == nil {
		schema = []sdk.Setting{}
	}
	sdk.WriteJSON(w, http.StatusOK, map[string]any{"schema": schema, "values": c.settingsFor(h.manifest, a.workspaceID)})
}

func coerceSetting(m *sdk.Manifest, key string, v any) (any, string) {
	for _, f := range m.Settings {
		if f.Key != key {
			continue
		}
		switch f.Type {
		case "string":
			if s, ok := v.(string); ok && len(s) <= 2000 {
				return s, ""
			}
		case "bool":
			if b, ok := v.(bool); ok {
				return b, ""
			}
		case "int":
			if n, ok := v.(float64); ok && n == math.Trunc(n) && math.Abs(n) <= 1e9 {
				return int64(n), ""
			}
		}
		return nil, "setting \"" + key + "\" must be a " + f.Type
	}
	return nil, "unknown setting \"" + key + "\""
}

// --- sandbox controls ---

func (c *Core) sandboxUsers(w http.ResponseWriter, _ *http.Request) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := []map[string]any{}
	for _, u := range c.data.Users {
		var memberships []map[string]string
		for i := range c.data.Workspaces {
			ws := &c.data.Workspaces[i]
			if role := roleIn(ws, u.ID); role != "" {
				memberships = append(memberships, map[string]string{"workspace": ws.Slug, "role": role})
			}
		}
		out = append(out, map[string]any{"id": u.ID, "name": u.Name, "email": u.Email, "token": u.Token, "workspaces": memberships})
	}
	list(w, out)
}

func (c *Core) sandboxReset(w http.ResponseWriter, _ *http.Request) {
	c.Reset()
	d := c.Data()
	sdk.WriteJSON(w, http.StatusOK, map[string]any{"reset": true, "workspaces": len(d.Workspaces), "projects": len(d.Projects),
		"items": len(d.Items), "comments": len(d.Comments), "sprints": len(d.Sprints), "users": len(d.Users)})
}

// sandboxFire fires a raw event: {"type": "...", "workspace": "northwind", "data": {...}}.
// With no "data", a sample payload from the seed is used.
func (c *Core) sandboxFire(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Type      string          `json:"type"`
		Workspace string          `json:"workspace"`
		Data      json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in); err != nil || !contains(sdk.KnownEvents, in.Type) {
		sdk.WriteError(w, http.StatusBadRequest, "bad_request", "send {\"type\": one of "+strings.Join(sdk.KnownEvents, ", ")+", \"workspace\": \"northwind\"}")
		return
	}
	c.mu.RLock()
	ws := c.workspace(in.Workspace)
	c.mu.RUnlock()
	if ws == nil {
		sdk.WriteError(w, http.StatusNotFound, "not_found", "workspace not found")
		return
	}
	e := c.SamplePayload(in.Type, ws.ID)
	if len(in.Data) > 0 {
		e.Data = in.Data
	}
	c.Fire(e)
	sdk.WriteJSON(w, http.StatusOK, map[string]any{"fired": e})
}

func (c *Core) sandboxCalls(w http.ResponseWriter, r *http.Request) {
	plugin := r.URL.Query().Get("plugin")
	out := []map[string]any{}
	for _, call := range c.Calls(plugin) {
		row := map[string]any{"plugin": call.Plugin, "method": call.Method, "detail": call.Detail, "error": nil}
		if call.Err != nil {
			row["error"] = call.Err.Error()
		}
		out = append(out, row)
	}
	list(w, out)
}
