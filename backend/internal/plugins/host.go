package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm/clause"

	sdk "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"

	"slate/internal/common"
	"slate/internal/features/items"
	"slate/internal/features/projects"
)

// actorKey carries the core actor. It is unexported, so a plugin can never
// forge it: a plugin may add its own sdk.Caller to a context, but the host
// only trusts the actor it put there itself.
type actorKey struct{}

// requestContext returns ctx carrying the signed-in actor for a plugin route.
func requestContext(ctx context.Context, a *common.Actor) context.Context {
	ctx = context.WithValue(ctx, actorKey{}, a)
	return sdk.WithCaller(ctx, sdk.Caller{
		UserID: a.UserID.String(), Name: a.Name, WorkspaceID: a.WorkspaceID.String(), Role: a.Role,
	})
}

// systemContext returns ctx for an event handler: the plugin acts on its own,
// read-only, inside the event's workspace.
func systemContext(ctx context.Context, pluginID, workspaceID string) (context.Context, error) {
	ws, err := uuid.Parse(workspaceID)
	if err != nil {
		return nil, err
	}
	a := &common.Actor{UserID: uuid.Nil, Name: "plugin:" + pluginID, WorkspaceID: ws, Role: common.RoleAdmin}
	ctx = context.WithValue(ctx, actorKey{}, a)
	return sdk.WithCaller(ctx, sdk.Caller{Name: a.Name, WorkspaceID: workspaceID, Role: common.RoleAdmin, System: true}), nil
}

func actorFrom(ctx context.Context) (*common.Actor, error) {
	a, ok := ctx.Value(actorKey{}).(*common.Actor)
	if !ok || a == nil {
		return nil, sdk.ErrNoWorkspace
	}
	return a, nil
}

// mapErr turns core errors into SDK errors without leaking internals.
func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if common.IsNotFound(err) {
		return sdk.ErrNotFound
	}
	if api := common.AsAPIError(err); api != nil && (api.Status == http.StatusForbidden || api.Status == http.StatusUnauthorized) {
		return sdk.ErrForbidden
	}
	return fmt.Errorf("slate host: %s", err.Error())
}

// host implements sdk.Host for one plugin.
type host struct {
	l    *loaded
	deps Deps
}

func (h *host) need(scope string) error {
	if !h.l.manifest.HasScope(scope) {
		err := fmt.Errorf("%w: scope %q", sdk.ErrNotDeclared, scope)
		h.l.problem("%v", err)
		return err
	}
	return nil
}

func (h *host) Items() sdk.ItemReader       { return itemReader{h} }
func (h *host) Projects() sdk.ProjectReader { return projectReader{h} }
func (h *host) Members() sdk.MemberReader   { return memberReader{h} }
func (h *host) Events() sdk.EventBus        { return eventBus{h} }
func (h *host) Storage() sdk.Storage        { return storage{h} }
func (h *host) Routes() sdk.Router          { return router{h} }
func (h *host) Settings() sdk.Settings      { return settings{h} }
func (h *host) Logger() *slog.Logger        { return h.l.logger }

// --- items ---

type itemReader struct{ h *host }

func (r itemReader) Get(ctx context.Context, key string) (*sdk.Item, error) {
	if err := r.h.need(sdk.ScopeItemsRead); err != nil {
		return nil, err
	}
	a, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	it, _, err := r.h.deps.Items.ByKey(a, strings.ToUpper(strings.TrimSpace(key)), projects.PermRead)
	if err != nil {
		return nil, mapErr(err)
	}
	dtos, err := r.h.deps.Items.Hydrate([]items.Item{*it})
	if err != nil || len(dtos) == 0 {
		return nil, mapErr(err)
	}
	out := toSDKItem(dtos[0])
	return &out, nil
}

func (r itemReader) List(ctx context.Context, q sdk.ItemQuery) ([]sdk.Item, error) {
	if err := r.h.need(sdk.ScopeItemsRead); err != nil {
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
	if limit > common.MaxPageSize {
		limit = common.MaxPageSize
	}
	f := items.Filter{Status: q.Statuses, Sort: "created", Dir: "desc"}
	if q.ProjectKey != "" {
		p, err := r.h.deps.Projects.Authorize(a, q.ProjectKey, projects.PermRead)
		if err != nil {
			return nil, mapErr(err)
		}
		f.ProjectIDs = []uuid.UUID{p.ID}
	}
	rows, _, err := r.h.deps.Items.Find(a, f, common.Pagination{Page: 1, PageSize: limit})
	if err != nil {
		return nil, mapErr(err)
	}
	dtos, err := r.h.deps.Items.Hydrate(rows)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]sdk.Item, len(dtos))
	for i, d := range dtos {
		out[i] = toSDKItem(d)
	}
	return out, nil
}

func toSDKItem(d items.ItemDTO) sdk.Item {
	out := sdk.Item{
		ID: d.ID.String(), Key: d.Key, ProjectKey: d.ProjectKey, Kind: d.Kind, Title: d.Title,
		Status: d.Status, Priority: d.Priority, Points: d.Points, ParentKey: d.ParentKey,
		DoneAt: d.DoneAt, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
	}
	if d.Assignee != nil {
		out.AssigneeID, out.AssigneeName = d.Assignee.ID.String(), d.Assignee.Name
	}
	if d.SprintID != nil {
		out.SprintID = d.SprintID.String()
	}
	if d.DueDate != nil {
		out.DueDate = *d.DueDate
	}
	return out
}

// --- projects ---

type projectReader struct{ h *host }

func (r projectReader) Get(ctx context.Context, key string) (*sdk.Project, error) {
	if err := r.h.need(sdk.ScopeProjectsRead); err != nil {
		return nil, err
	}
	a, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	d, err := r.h.deps.Projects.Get(a, key)
	if err != nil {
		return nil, mapErr(err)
	}
	return &sdk.Project{ID: d.ID.String(), Key: d.Key, Name: d.Name, Status: d.Status}, nil
}

func (r projectReader) List(ctx context.Context) ([]sdk.Project, error) {
	if err := r.h.need(sdk.ScopeProjectsRead); err != nil {
		return nil, err
	}
	a, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := r.h.deps.Projects.List(a, "")
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]sdk.Project, len(rows))
	for i, d := range rows {
		out[i] = sdk.Project{ID: d.ID.String(), Key: d.Key, Name: d.Name, Status: d.Status}
	}
	return out, nil
}

// --- members ---

type memberReader struct{ h *host }

func (r memberReader) List(ctx context.Context) ([]sdk.Member, error) {
	if err := r.h.need(sdk.ScopeMembersRead); err != nil {
		return nil, err
	}
	a, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := r.h.deps.Workspaces.Members(a)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]sdk.Member, len(rows))
	for i, m := range rows {
		out[i] = sdk.Member{UserID: m.UserID.String(), Name: m.Name, Role: m.Role}
	}
	return out, nil
}

// --- events ---

type eventBus struct{ h *host }

func (b eventBus) Subscribe(eventType string, fn sdk.EventHandler) error {
	if !b.h.l.manifest.HasEvent(eventType) {
		err := fmt.Errorf("%w: event %q", sdk.ErrNotDeclared, eventType)
		b.h.l.problem("%v", err)
		return err
	}
	b.h.l.mu.Lock()
	defer b.h.l.mu.Unlock()
	b.h.l.handlers[eventType] = append(b.h.l.handlers[eventType], fn)
	return nil
}

// --- storage ---

const (
	maxKeyLen   = 200
	maxValueLen = 64 << 10
)

type storage struct{ h *host }

func (s storage) scope(ctx context.Context) (uuid.UUID, error) {
	if err := s.h.need(sdk.ScopeStorage); err != nil {
		return uuid.Nil, err
	}
	a, err := actorFrom(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	return a.WorkspaceID, nil
}

func (s storage) Get(ctx context.Context, key string) ([]byte, bool, error) {
	ws, err := s.scope(ctx)
	if err != nil {
		return nil, false, err
	}
	var row KV
	res := s.h.deps.DB.WithContext(ctx).Where("plugin_id = ? AND workspace_id = ? AND key = ?", s.h.l.manifest.ID, ws, key).Limit(1).Find(&row)
	if res.Error != nil {
		return nil, false, mapErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, false, nil
	}
	return row.Value, true, nil
}

func (s storage) Set(ctx context.Context, key string, value []byte) error {
	ws, err := s.scope(ctx)
	if err != nil {
		return err
	}
	if key == "" || len(key) > maxKeyLen || len(value) > maxValueLen {
		return sdk.ErrTooLarge
	}
	row := KV{PluginID: s.h.l.manifest.ID, WorkspaceID: ws, Key: key, Value: value, UpdatedAt: time.Now().UTC()}
	return mapErr(s.h.deps.DB.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "plugin_id"}, {Name: "workspace_id"}, {Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"}),
	}).Create(&row).Error)
}

func (s storage) Delete(ctx context.Context, key string) error {
	ws, err := s.scope(ctx)
	if err != nil {
		return err
	}
	return mapErr(s.h.deps.DB.WithContext(ctx).Where("plugin_id = ? AND workspace_id = ? AND key = ?", s.h.l.manifest.ID, ws, key).Delete(&KV{}).Error)
}

func (s storage) List(ctx context.Context, prefix string) ([]sdk.KV, error) {
	ws, err := s.scope(ctx)
	if err != nil {
		return nil, err
	}
	var rows []KV
	err = s.h.deps.DB.WithContext(ctx).
		Where("plugin_id = ? AND workspace_id = ? AND key LIKE ? ESCAPE '\\'", s.h.l.manifest.ID, ws, likePrefix(prefix)).
		Order("key").Limit(10000).Find(&rows).Error
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]sdk.KV, len(rows))
	for i, r := range rows {
		out[i] = sdk.KV{Key: r.Key, Value: r.Value}
	}
	return out, nil
}

// likePrefix escapes LIKE wildcards so prefix is matched literally.
func likePrefix(prefix string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(prefix) + "%"
}

// --- routes ---

type router struct{ h *host }

func (rt router) Handle(method, pattern string, fn http.HandlerFunc) error {
	if !rt.h.l.manifest.HasRoute(method, pattern) {
		err := fmt.Errorf("%w: route %s %s", sdk.ErrNotDeclared, method, pattern)
		rt.h.l.problem("%v", err)
		return err
	}
	rt.h.l.mux.HandleFunc(method+" "+pattern, fn)
	return nil
}

// --- settings ---

type settings struct{ h *host }

func (s settings) Get(ctx context.Context) (map[string]any, error) {
	if err := s.h.need(sdk.ScopeSettingsRead); err != nil {
		return nil, err
	}
	a, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	return loadSettings(ctx, s.h.deps, s.h.l.manifest, a.WorkspaceID)
}

// loadSettings merges stored values over the manifest defaults.
func loadSettings(ctx context.Context, deps Deps, m *sdk.Manifest, ws uuid.UUID) (map[string]any, error) {
	out := map[string]any{}
	for _, f := range m.Settings {
		if f.Default != nil {
			out[f.Key] = f.Default
		}
	}
	var row SettingsRow
	res := deps.DB.WithContext(ctx).Where("plugin_id = ? AND workspace_id = ?", m.ID, ws).Limit(1).Find(&row)
	if res.Error != nil {
		return nil, mapErr(res.Error)
	}
	if res.RowsAffected > 0 && row.Values != "" {
		var stored map[string]any
		if err := json.Unmarshal([]byte(row.Values), &stored); err != nil {
			return nil, errors.New("slate host: stored settings are unreadable")
		}
		for k, v := range stored {
			out[k] = v
		}
	}
	return out, nil
}

var _ sdk.Host = (*host)(nil)
