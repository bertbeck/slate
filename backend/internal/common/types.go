package common

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Context keys shared between middleware and handlers.
const (
	RequestIDKey = "request_id"
	UserKey      = "auth_user"
	UserIDKey    = "auth_user_id"
	TokenKey     = "auth_api_token"
	ActorKey     = "actor"
	DeviceIDKey  = "device_id"
)

// Workspace roles.
const (
	RoleOwner  = "owner"
	RoleAdmin  = "admin"
	RoleMember = "member"
	RoleGuest  = "guest"
)

// ValidRole reports whether r is a workspace role.
func ValidRole(r string) bool {
	switch r {
	case RoleOwner, RoleAdmin, RoleMember, RoleGuest:
		return true
	}
	return false
}

// Actor is the authenticated principal inside one workspace: a person, and
// optionally the API token they are acting through.
type Actor struct {
	UserID      uuid.UUID
	Name        string
	Email       string
	WorkspaceID uuid.UUID
	Role        string
	TokenID     *uuid.UUID
	TokenName   string
}

func (a *Actor) IsOwner() bool  { return a.Role == RoleOwner }
func (a *Actor) IsAdmin() bool  { return a.Role == RoleOwner || a.Role == RoleAdmin }
func (a *Actor) IsGuest() bool  { return a.Role == RoleGuest }
func (a *Actor) CanWrite() bool { return a.IsAdmin() || a.Role == RoleMember }

// Label is how the activity log names the actor.
func (a *Actor) Label() string {
	if a.TokenName != "" {
		return a.Name + " via token '" + a.TokenName + "'"
	}
	return a.Name
}

// ActorFrom returns the workspace-scoped actor placed by the scope middleware.
func ActorFrom(c *gin.Context) (*Actor, error) {
	if v, ok := c.Get(ActorKey); ok {
		if a, ok := v.(*Actor); ok {
			return a, nil
		}
	}
	return nil, ErrUnauthorized("sign in to do that")
}

// UserIDFrom returns the authenticated user's id (uuid.Nil when anonymous).
func UserIDFrom(c *gin.Context) uuid.UUID {
	if v, ok := c.Get(UserIDKey); ok {
		if id, ok := v.(uuid.UUID); ok {
			return id
		}
	}
	return uuid.Nil
}

// StringList is a []string persisted as a JSONB column.
type StringList []string

func (s StringList) Value() (driver.Value, error) {
	if s == nil {
		return "[]", nil
	}
	b, err := json.Marshal([]string(s))
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (s *StringList) Scan(v any) error {
	if v == nil {
		*s = StringList{}
		return nil
	}
	var raw []byte
	switch t := v.(type) {
	case []byte:
		raw = t
	case string:
		raw = []byte(t)
	default:
		return fmt.Errorf("common: cannot scan %T into StringList", v)
	}
	if len(raw) == 0 {
		*s = StringList{}
		return nil
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	*s = out
	return nil
}

func (StringList) GormDataType() string { return "jsonb" }

// Contains reports whether the list holds v.
func (s StringList) Contains(v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// JSON is an arbitrary JSON document persisted as JSONB.
type JSON json.RawMessage

func (j JSON) Value() (driver.Value, error) {
	if len(j) == 0 {
		return "null", nil
	}
	return string(j), nil
}

func (j *JSON) Scan(v any) error {
	if v == nil {
		*j = nil
		return nil
	}
	switch t := v.(type) {
	case []byte:
		*j = append(JSON{}, t...)
	case string:
		*j = JSON(t)
	default:
		return fmt.Errorf("common: cannot scan %T into JSON", v)
	}
	return nil
}

func (JSON) GormDataType() string { return "jsonb" }

func (j JSON) MarshalJSON() ([]byte, error) {
	if len(j) == 0 {
		return []byte("null"), nil
	}
	return j, nil
}

func (j *JSON) UnmarshalJSON(data []byte) error {
	*j = append((*j)[:0], data...)
	return nil
}

// ToJSON marshals v into a JSON value (nil on failure).
func ToJSON(v any) JSON {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return JSON(b)
}

// ParseUUID parses a UUID or returns a bad_request APIError.
func ParseUUID(raw, field string) (uuid.UUID, error) {
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		return uuid.Nil, ErrBadRequest("%s must be a valid uuid", field)
	}
	return id, nil
}

// Ptr returns a pointer to v.
func Ptr[T any](v T) *T { return &v }

// Deref returns *p or the zero value when p is nil.
func Deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// NilIfEmpty returns nil for an empty/whitespace string, else a pointer to it.
func NilIfEmpty(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}

// Clamp bounds v to [lo, hi].
func Clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// DateOnly truncates t to midnight UTC — the app's notion of "a day".
func DateOnly(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// Today is DateOnly(now).
func Today() time.Time { return DateOnly(time.Now()) }

// DateString formats a date as YYYY-MM-DD.
func DateString(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format("2006-01-02")
	return &s
}

// ParseDate parses YYYY-MM-DD (also accepts a full RFC 3339 timestamp).
func ParseDate(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if t, err := time.Parse("2006-01-02", raw); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return DateOnly(t), nil
	}
	return time.Time{}, ErrBadRequest("dates must look like 2026-10-31")
}

// Slugify makes a url-safe lowercase slug.
func Slugify(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		default:
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

// Progress is the "honest number": points-weighted when points exist, else item counts.
type Progress struct {
	Basis   string  `json:"basis"` // points | items
	Done    int     `json:"done"`
	Total   int     `json:"total"`
	Percent float64 `json:"percent"`
}

// NewProgress picks points when any work is pointed, otherwise counts items.
func NewProgress(doneItems, totalItems, donePoints, totalPoints int) Progress {
	p := Progress{Basis: "items", Done: doneItems, Total: totalItems}
	if totalPoints > 0 {
		p = Progress{Basis: "points", Done: donePoints, Total: totalPoints}
	}
	if p.Total > 0 {
		p.Percent = float64(int(float64(p.Done)/float64(p.Total)*1000+0.5)) / 10
	}
	return p
}
