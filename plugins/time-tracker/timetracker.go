// Package timetracker is the Time Tracker sample plugin for Slate.
//
// Members start and stop a timer on an item. Finished timers become time
// entries in plugin storage. A running timer stops by itself when its item
// moves to Done. Members see their own time; workspace admins see everyone's.
//
// The plugin uses only the Slate SDK.
package timetracker

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	sdk "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"
)

//go:embed plugin.json
var manifest []byte

// Plugin is the Time Tracker plugin. The zero value is not usable; call [New].
type Plugin struct {
	host sdk.Host
	// Now returns the current time. Tests replace it.
	Now func() time.Time
}

// New returns a Time Tracker plugin.
func New() *Plugin { return &Plugin{Now: func() time.Time { return time.Now().UTC() }} }

// ID implements sdk.Plugin.
func (p *Plugin) ID() string { return "time-tracker" }

// Name implements sdk.Plugin.
func (p *Plugin) Name() string { return "Time Tracker" }

// Version implements sdk.Plugin.
func (p *Plugin) Version() string { return "0.1.0" }

// SDKVersion implements sdk.Plugin.
func (p *Plugin) SDKVersion() string { return "0.1.0" }

// Manifest implements sdk.Plugin.
func (p *Plugin) Manifest() []byte { return manifest }

// Init registers the plugin's routes and its item.status_changed handler.
func (p *Plugin) Init(_ context.Context, host sdk.Host) error {
	p.host = host
	r := host.Routes()
	for _, rt := range []struct {
		method, path string
		h            http.HandlerFunc
	}{
		{http.MethodPost, "/items/{key}/start", p.start},
		{http.MethodPost, "/items/{key}/stop", p.stop},
		{http.MethodGet, "/items/{key}", p.itemTotals},
		{http.MethodGet, "/projects/{key}/totals", p.projectTotals},
		{http.MethodGet, "/me/running", p.myRunning},
	} {
		if err := r.Handle(rt.method, rt.path, rt.h); err != nil {
			return err
		}
	}
	return host.Events().Subscribe(sdk.EventItemStatusChanged, p.onStatusChanged)
}

// Shutdown implements sdk.Plugin. Timers live in storage, so nothing to flush.
func (p *Plugin) Shutdown(context.Context) error { return nil }

// Running is a timer that has not been stopped yet.
type Running struct {
	ItemKey    string    `json:"item_key"`
	ProjectKey string    `json:"project_key"`
	UserName   string    `json:"user_name"`
	StartedAt  time.Time `json:"started_at"`
}

// Entry is one finished stretch of time on an item.
type Entry struct {
	ItemKey    string    `json:"item_key"`
	ProjectKey string    `json:"project_key"`
	UserID     string    `json:"user_id"`
	UserName   string    `json:"user_name"`
	StartedAt  time.Time `json:"started_at"`
	EndedAt    time.Time `json:"ended_at"`
	Seconds    int64     `json:"seconds"`
	// StoppedBy is "user" or "auto" (the item moved to Done).
	StoppedBy string `json:"stopped_by"`
	// Capped is true when the entry was cut to the admin's maximum length.
	Capped bool `json:"capped,omitempty"`
}

// MemberTotal is one person's total time.
type MemberTotal struct {
	UserID   string `json:"user_id"`
	UserName string `json:"user_name"`
	Seconds  int64  `json:"seconds"`
}

// Storage keys. Keys end in ":" before a variable part so prefixes never
// match a longer key (BAG-1 vs BAG-10).
func runKey(userID string) string               { return "run:" + userID }
func runIndexKey(itemKey, userID string) string { return "runidx:" + itemKey + ":" + userID }
func runIndexPrefix(itemKey string) string      { return "runidx:" + itemKey + ":" }
func itemEntryPrefix(projectKey, itemKey string) string {
	return "entry:" + projectKey + ":" + itemKey + ":"
}
func projectEntryPrefix(projectKey string) string { return "entry:" + projectKey + ":" }
func entryKey(e Entry) string {
	return fmt.Sprintf("%s%s:%d", itemEntryPrefix(e.ProjectKey, e.ItemKey), e.UserID, e.StartedAt.UnixNano())
}

// --- HTTP handlers ---

func (p *Plugin) start(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, ok := p.person(w, r)
	if !ok {
		return
	}
	if !c.CanWrite() {
		sdk.WriteError(w, http.StatusForbidden, "forbidden", "guests cannot track time")
		return
	}
	it, err := p.host.Items().Get(ctx, r.PathValue("key"))
	if err != nil {
		sdk.WriteHostError(w, err)
		return
	}
	if it.Status == sdk.StatusDone {
		sdk.WriteError(w, http.StatusConflict, "conflict", it.Key+" is done; reopen it to track time")
		return
	}
	// One timer per person: starting a new one stops the old one.
	var stopped *Entry
	if cur, ok, err := p.running(ctx, c.UserID); err != nil {
		sdk.WriteHostError(w, err)
		return
	} else if ok {
		if cur.ItemKey == it.Key {
			sdk.WriteJSON(w, http.StatusOK, map[string]any{"running": cur, "stopped": nil})
			return
		}
		if stopped, err = p.finish(ctx, c.UserID, *cur, "user"); err != nil {
			sdk.WriteHostError(w, err)
			return
		}
	}
	run := Running{ItemKey: it.Key, ProjectKey: it.ProjectKey, UserName: c.Name, StartedAt: p.Now()}
	if err := p.putJSON(ctx, runKey(c.UserID), run); err != nil {
		sdk.WriteHostError(w, err)
		return
	}
	if err := p.host.Storage().Set(ctx, runIndexKey(it.Key, c.UserID), []byte("1")); err != nil {
		sdk.WriteHostError(w, err)
		return
	}
	p.host.Logger().Info("timer started", "item", it.Key, "user", c.UserID)
	sdk.WriteJSON(w, http.StatusCreated, map[string]any{"running": run, "stopped": stopped})
}

func (p *Plugin) stop(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, ok := p.person(w, r)
	if !ok {
		return
	}
	key := r.PathValue("key")
	cur, ok, err := p.running(ctx, c.UserID)
	if err != nil {
		sdk.WriteHostError(w, err)
		return
	}
	if !ok || cur.ItemKey != key {
		sdk.WriteError(w, http.StatusConflict, "conflict", "you have no timer running on "+key)
		return
	}
	e, err := p.finish(ctx, c.UserID, *cur, "user")
	if err != nil {
		sdk.WriteHostError(w, err)
		return
	}
	sdk.WriteJSON(w, http.StatusOK, map[string]any{"entry": e})
}

func (p *Plugin) itemTotals(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, ok := p.person(w, r)
	if !ok {
		return
	}
	it, err := p.host.Items().Get(ctx, r.PathValue("key"))
	if err != nil {
		sdk.WriteHostError(w, err)
		return
	}
	entries, err := p.entries(ctx, itemEntryPrefix(it.ProjectKey, it.Key))
	if err != nil {
		sdk.WriteHostError(w, err)
		return
	}
	var total, mine int64
	for _, e := range entries {
		total += e.Seconds
		if e.UserID == c.UserID {
			mine += e.Seconds
		}
	}
	out := map[string]any{"item_key": it.Key, "total_seconds": total, "my_seconds": mine, "running": nil}
	if cur, ok, err := p.running(ctx, c.UserID); err == nil && ok && cur.ItemKey == it.Key {
		out["running"] = cur
	}
	if c.IsAdmin() {
		out["by_member"] = byMember(entries)
	}
	sdk.WriteJSON(w, http.StatusOK, out)
}

func (p *Plugin) projectTotals(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, ok := p.person(w, r)
	if !ok {
		return
	}
	proj, err := p.host.Projects().Get(ctx, r.PathValue("key"))
	if err != nil {
		sdk.WriteHostError(w, err)
		return
	}
	entries, err := p.entries(ctx, projectEntryPrefix(proj.Key))
	if err != nil {
		sdk.WriteHostError(w, err)
		return
	}
	if !c.IsAdmin() { // members see only their own time
		mineOnly := entries[:0]
		for _, e := range entries {
			if e.UserID == c.UserID {
				mineOnly = append(mineOnly, e)
			}
		}
		entries = mineOnly
	}
	var total int64
	perItem := map[string]int64{}
	for _, e := range entries {
		total += e.Seconds
		perItem[e.ItemKey] += e.Seconds
	}
	sdk.WriteJSON(w, http.StatusOK, map[string]any{
		"project_key":   proj.Key,
		"total_seconds": total,
		"by_member":     byMember(entries),
		"by_item":       perItem,
		"scope":         map[bool]string{true: "everyone", false: "mine"}[c.IsAdmin()],
	})
}

func (p *Plugin) myRunning(w http.ResponseWriter, r *http.Request) {
	c, ok := p.person(w, r)
	if !ok {
		return
	}
	cur, ok, err := p.running(r.Context(), c.UserID)
	if err != nil {
		sdk.WriteHostError(w, err)
		return
	}
	if !ok {
		sdk.WriteJSON(w, http.StatusOK, map[string]any{"running": nil})
		return
	}
	sdk.WriteJSON(w, http.StatusOK, map[string]any{"running": cur})
}

// --- events ---

// onStatusChanged stops every running timer on an item that moved to Done.
func (p *Plugin) onStatusChanged(ctx context.Context, e sdk.Event) error {
	d, err := e.DecodeStatusChanged()
	if err != nil {
		return err
	}
	if d.To != sdk.StatusDone {
		return nil
	}
	idx, err := p.host.Storage().List(ctx, runIndexPrefix(d.ItemKey))
	if err != nil {
		return err
	}
	for _, kv := range idx {
		userID := strings.TrimPrefix(kv.Key, runIndexPrefix(d.ItemKey))
		cur, ok, err := p.running(ctx, userID)
		if err != nil {
			return err
		}
		if !ok || cur.ItemKey != d.ItemKey { // stale index entry
			_ = p.host.Storage().Delete(ctx, kv.Key)
			continue
		}
		if _, err := p.finish(ctx, userID, *cur, "auto"); err != nil {
			return err
		}
		p.host.Logger().Info("timer auto-stopped", "item", d.ItemKey, "user", userID)
	}
	return nil
}

// --- helpers ---

// person returns the signed-in caller, rejecting system calls.
func (p *Plugin) person(w http.ResponseWriter, r *http.Request) (sdk.Caller, bool) {
	c, ok := sdk.CallerFrom(r.Context())
	if !ok || c.System || c.UserID == "" {
		sdk.WriteError(w, http.StatusUnauthorized, "unauthorized", "sign in first")
		return sdk.Caller{}, false
	}
	return c, true
}

func (p *Plugin) running(ctx context.Context, userID string) (*Running, bool, error) {
	raw, ok, err := p.host.Storage().Get(ctx, runKey(userID))
	if err != nil || !ok {
		return nil, false, err
	}
	var run Running
	if err := json.Unmarshal(raw, &run); err != nil {
		return nil, false, err
	}
	return &run, true, nil
}

// finish turns a running timer into an entry and clears it.
func (p *Plugin) finish(ctx context.Context, userID string, run Running, by string) (*Entry, error) {
	end := p.Now()
	if end.Before(run.StartedAt) {
		end = run.StartedAt
	}
	e := Entry{ItemKey: run.ItemKey, ProjectKey: run.ProjectKey, UserID: userID, UserName: run.UserName,
		StartedAt: run.StartedAt, EndedAt: end, StoppedBy: by}
	if limit := p.maxEntry(ctx); limit > 0 && end.Sub(run.StartedAt) > limit {
		e.EndedAt, e.Capped = run.StartedAt.Add(limit), true
	}
	e.Seconds = int64(e.EndedAt.Sub(e.StartedAt) / time.Second)
	if err := p.putJSON(ctx, entryKey(e), e); err != nil {
		return nil, err
	}
	st := p.host.Storage()
	if err := st.Delete(ctx, runKey(userID)); err != nil {
		return nil, err
	}
	if err := st.Delete(ctx, runIndexKey(run.ItemKey, userID)); err != nil {
		return nil, err
	}
	return &e, nil
}

// maxEntry reads the admin's cap; 0 means no cap.
func (p *Plugin) maxEntry(ctx context.Context) time.Duration {
	s, err := p.host.Settings().Get(ctx)
	if err != nil {
		return 0
	}
	var hours float64
	switch v := s["max_hours_per_entry"].(type) {
	case int:
		hours = float64(v)
	case int64:
		hours = float64(v)
	case float64:
		hours = v
	case json.Number:
		hours, _ = v.Float64()
	}
	if hours <= 0 {
		return 0
	}
	return time.Duration(hours * float64(time.Hour))
}

func (p *Plugin) entries(ctx context.Context, prefix string) ([]Entry, error) {
	kvs, err := p.host.Storage().List(ctx, prefix)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(kvs))
	for _, kv := range kvs {
		var e Entry
		if err := json.Unmarshal(kv.Value, &e); err != nil {
			p.host.Logger().Warn("skipping unreadable entry", "key", kv.Key)
			continue
		}
		out = append(out, e)
	}
	return out, nil
}

func (p *Plugin) putJSON(ctx context.Context, key string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return p.host.Storage().Set(ctx, key, raw)
}

func byMember(entries []Entry) []MemberTotal {
	m := map[string]*MemberTotal{}
	for _, e := range entries {
		t := m[e.UserID]
		if t == nil {
			t = &MemberTotal{UserID: e.UserID, UserName: e.UserName}
			m[e.UserID] = t
		}
		t.Seconds += e.Seconds
	}
	out := make([]MemberTotal, 0, len(m))
	for _, t := range m {
		out = append(out, *t)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Seconds != out[j].Seconds {
			return out[i].Seconds > out[j].Seconds
		}
		return out[i].UserName < out[j].UserName
	})
	return out
}

var _ sdk.Plugin = (*Plugin)(nil)
