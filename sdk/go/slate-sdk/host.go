package slatesdk

import (
	"context"
	"log/slog"
	"net/http"
)

// Host is everything a plugin can touch. A plugin never gets direct database
// access or Slate's internal packages; it only gets this interface.
//
// Data-access methods take a context. Inside an HTTP handler, pass the
// request's context: calls then run with the signed-in caller's permissions.
// Inside an event handler, pass the event's context: calls then run with the
// plugin's own read access, limited to the event's workspace.
type Host interface {
	// Items gives read-only access to items. Requires scope "items:read".
	Items() ItemReader
	// Projects gives read-only access to projects. Requires scope "projects:read".
	Projects() ProjectReader
	// Members gives read-only access to workspace members. Requires scope "members:read".
	Members() MemberReader
	// Events lets the plugin subscribe to events declared in its manifest.
	Events() EventBus
	// Storage is key-value storage private to this plugin and workspace.
	// Requires scope "storage".
	Storage() Storage
	// Routes registers HTTP handlers under the plugin's own URL prefix.
	Routes() Router
	// Settings reads the workspace admin's settings for this plugin.
	// Requires scope "settings:read".
	Settings() Settings
	// Logger returns a logger tagged with the plugin ID.
	Logger() *slog.Logger
}

// ItemReader reads items the current caller (or, in an event handler, the
// plugin) is allowed to see.
type ItemReader interface {
	// Get returns one item by key (for example "BAG-12"), or [ErrNotFound].
	Get(ctx context.Context, key string) (*Item, error)
	// List returns items matching q, newest first.
	List(ctx context.Context, q ItemQuery) ([]Item, error)
}

// ItemQuery filters [ItemReader.List]. Zero values mean "any".
type ItemQuery struct {
	// ProjectKey limits results to one project, for example "BAG".
	ProjectKey string
	// Statuses limits results to these statuses.
	Statuses []string
	// Limit caps the number of results (1–200, default 50).
	Limit int
}

// ProjectReader reads projects visible to the caller.
type ProjectReader interface {
	// Get returns one project by key, or [ErrNotFound].
	Get(ctx context.Context, key string) (*Project, error)
	// List returns all visible, non-archived projects.
	List(ctx context.Context) ([]Project, error)
}

// MemberReader reads the members of the current workspace.
type MemberReader interface {
	// List returns every member of the workspace.
	List(ctx context.Context) ([]Member, error)
}

// EventHandler handles one event. ctx carries the event's workspace; pass it
// to Host calls made while handling the event. Errors are logged, not retried.
type EventHandler func(ctx context.Context, e Event) error

// EventBus subscribes to Slate events. Events are delivered after the change
// is committed, in order, on a background worker. Handlers must be quick.
type EventBus interface {
	// Subscribe registers h for one event type. The type must be listed in the
	// manifest's "events", otherwise Subscribe returns [ErrNotDeclared].
	Subscribe(eventType string, h EventHandler) error
}

// KV is one key-value pair returned by [Storage.List].
type KV struct {
	Key   string
	Value []byte
}

// Storage is a key-value store namespaced per plugin and per workspace.
// Keys are 1–200 characters; values are at most 64 KiB.
type Storage interface {
	// Get returns the value for key and whether it exists.
	Get(ctx context.Context, key string) ([]byte, bool, error)
	// Set creates or replaces the value for key.
	Set(ctx context.Context, key string, value []byte) error
	// Delete removes key. Deleting a missing key is not an error.
	Delete(ctx context.Context, key string) error
	// List returns every pair whose key starts with prefix, sorted by key.
	List(ctx context.Context, prefix string) ([]KV, error)
}

// Router registers HTTP handlers under the plugin's prefix:
//
//	/api/v1/workspaces/{ws}/plugins/{pluginId}/...
//
// Patterns use net/http ServeMux syntax without the method, for example
// "/items/{key}/start". Path values are read with r.PathValue("key").
// Every request is authenticated and scoped to a workspace before it reaches
// the plugin; use [CallerFrom] to see who is calling.
type Router interface {
	// Handle registers h for method and pattern. The pair must be listed in
	// the manifest's "routes", otherwise Handle returns [ErrNotDeclared].
	Handle(method, pattern string, h http.HandlerFunc) error
}

// Settings reads admin-configured settings, merged over the defaults declared
// in the manifest's "settings" schema.
type Settings interface {
	// Get returns the current workspace's settings for this plugin.
	Get(ctx context.Context) (map[string]any, error)
}
