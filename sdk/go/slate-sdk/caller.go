package slatesdk

import "context"

// Caller describes who a Host call is made for.
type Caller struct {
	// UserID is the signed-in user, or empty for the plugin itself (System).
	UserID string
	// Name is the user's display name.
	Name string
	// WorkspaceID is the workspace the request or event belongs to.
	WorkspaceID string
	// Role is the user's workspace role (owner, admin, member, guest).
	Role string
	// System is true inside event handlers, where the plugin acts on its own.
	System bool
}

// IsAdmin reports whether the caller is a workspace owner or admin.
func (c Caller) IsAdmin() bool { return c.Role == RoleOwner || c.Role == RoleAdmin }

// CanWrite reports whether the caller may change things (not a guest).
func (c Caller) CanWrite() bool { return c.IsAdmin() || c.Role == RoleMember }

type callerKey struct{}

// WithCaller returns a context carrying c. Hosts call this before invoking a
// plugin; plugins normally only read it with [CallerFrom].
func WithCaller(ctx context.Context, c Caller) context.Context {
	return context.WithValue(ctx, callerKey{}, c)
}

// CallerFrom returns the caller carried by ctx.
func CallerFrom(ctx context.Context) (Caller, bool) {
	c, ok := ctx.Value(callerKey{}).(Caller)
	return c, ok
}
