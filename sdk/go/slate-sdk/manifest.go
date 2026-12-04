package slatesdk

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// Scopes a plugin can request in v0.1.
const (
	ScopeItemsRead    = "items:read"
	ScopeProjectsRead = "projects:read"
	ScopeMembersRead  = "members:read"
	ScopeStorage      = "storage"
	ScopeSettingsRead = "settings:read"
)

// KnownScopes lists every scope in this SDK version.
var KnownScopes = []string{ScopeItemsRead, ScopeProjectsRead, ScopeMembersRead, ScopeStorage, ScopeSettingsRead}

// UI slots a frontend plugin can fill in v0.1.
const (
	SlotItemSidePanel     = "item.side_panel"
	SlotProjectTab        = "project.tab"
	SlotWorkspaceSettings = "workspace.settings"
	SlotSidebarNav        = "sidebar.nav"
)

// KnownSlots lists every UI slot in this SDK version.
var KnownSlots = []string{SlotItemSidePanel, SlotProjectTab, SlotWorkspaceSettings, SlotSidebarNav}

// Manifest is the parsed plugin.json.
type Manifest struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Version     string    `json:"version"`
	SDKVersion  string    `json:"sdkVersion"`
	Description string    `json:"description,omitempty"`
	Scopes      []string  `json:"scopes"`
	Events      []string  `json:"events"`
	Routes      []Route   `json:"routes"`
	UI          []UISlot  `json:"ui"`
	Settings    []Setting `json:"settings"`
}

// Route is one declared HTTP route, relative to the plugin prefix.
type Route struct {
	Method string `json:"method"`
	Path   string `json:"path"`
}

// UISlot is one declared frontend extension.
type UISlot struct {
	Slot  string `json:"slot"`
	ID    string `json:"id"`
	Label string `json:"label,omitempty"`
}

// Setting is one field of the plugin's admin settings schema.
type Setting struct {
	Key     string `json:"key"`
	Type    string `json:"type"` // "string", "bool" or "int"
	Label   string `json:"label"`
	Default any    `json:"default,omitempty"`
}

var (
	idRe      = regexp.MustCompile(`^[a-z][a-z0-9-]{1,39}$`)
	semverRe  = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)$`)
	settingRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	methods   = map[string]bool{http.MethodGet: true, http.MethodPost: true, http.MethodPut: true, http.MethodPatch: true, http.MethodDelete: true}
)

// ParseManifest parses and validates plugin.json.
func ParseManifest(raw []byte) (*Manifest, error) {
	var m Manifest
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("plugin.json: %w", err)
	}
	if err := m.Validate(); err != nil {
		return nil, err
	}
	return &m, nil
}

// Validate checks the manifest against this SDK version.
func (m *Manifest) Validate() error {
	var errs []string
	bad := func(format string, args ...any) { errs = append(errs, fmt.Sprintf(format, args...)) }
	if !idRe.MatchString(m.ID) {
		bad("id %q must be 2–40 lowercase letters, digits or dashes, starting with a letter", m.ID)
	}
	if strings.TrimSpace(m.Name) == "" {
		bad("name is required")
	}
	if !semverRe.MatchString(m.Version) {
		bad("version %q must be MAJOR.MINOR.PATCH", m.Version)
	}
	if err := CheckSDKCompatible(m.SDKVersion); err != nil {
		bad("%v", err)
	}
	for _, s := range m.Scopes {
		if !contains(KnownScopes, s) {
			bad("unknown scope %q", s)
		}
	}
	for _, e := range m.Events {
		if !contains(KnownEvents, e) {
			bad("unknown event %q", e)
		}
	}
	seen := map[string]bool{}
	for _, r := range m.Routes {
		if !methods[r.Method] {
			bad("route %s %s: method must be GET, POST, PUT, PATCH or DELETE", r.Method, r.Path)
		}
		if !strings.HasPrefix(r.Path, "/") || strings.Contains(r.Path, "..") || strings.ContainsAny(r.Path, " ?#") {
			bad("route %s %s: path must start with / and contain no spaces, ?, # or ..", r.Method, r.Path)
		}
		k := r.Method + " " + r.Path
		if seen[k] {
			bad("route %s declared twice", k)
		}
		seen[k] = true
	}
	for _, u := range m.UI {
		if !contains(KnownSlots, u.Slot) {
			bad("unknown UI slot %q", u.Slot)
		}
		if !idRe.MatchString(u.ID) {
			bad("UI slot id %q must be lowercase letters, digits or dashes", u.ID)
		}
	}
	for _, s := range m.Settings {
		if !settingRe.MatchString(s.Key) {
			bad("setting key %q must be lowercase letters, digits or underscores", s.Key)
		}
		if s.Type != "string" && s.Type != "bool" && s.Type != "int" {
			bad("setting %q: type must be string, bool or int", s.Key)
		}
	}
	if len(m.Settings) > 0 && !m.HasScope(ScopeSettingsRead) {
		bad("settings are declared but scope %q is missing", ScopeSettingsRead)
	}
	if len(errs) > 0 {
		return fmt.Errorf("plugin.json is invalid:\n  - %s", strings.Join(errs, "\n  - "))
	}
	return nil
}

// HasScope reports whether the manifest declares scope.
func (m *Manifest) HasScope(scope string) bool { return contains(m.Scopes, scope) }

// HasEvent reports whether the manifest declares event type t.
func (m *Manifest) HasEvent(t string) bool { return contains(m.Events, t) }

// HasRoute reports whether the manifest declares method + path.
func (m *Manifest) HasRoute(method, path string) bool {
	for _, r := range m.Routes {
		if r.Method == method && r.Path == path {
			return true
		}
	}
	return false
}

// CheckSDKCompatible reports whether a plugin built for required can run on
// this SDK. Policy: same major version; for 0.x, same minor version too; and
// required must not be newer than [Version].
func CheckSDKCompatible(required string) error {
	rq := semverRe.FindStringSubmatch(required)
	if rq == nil {
		return fmt.Errorf("sdkVersion %q must be MAJOR.MINOR.PATCH", required)
	}
	have := semverRe.FindStringSubmatch(Version)
	rMaj, rMin, rPat := atoi(rq[1]), atoi(rq[2]), atoi(rq[3])
	hMaj, hMin, hPat := atoi(have[1]), atoi(have[2]), atoi(have[3])
	switch {
	case rMaj != hMaj:
		return fmt.Errorf("sdkVersion %s is not compatible with SDK %s (different major version)", required, Version)
	case rMaj == 0 && rMin != hMin:
		return fmt.Errorf("sdkVersion %s is not compatible with SDK %s (0.x minor versions are not compatible)", required, Version)
	case rMin > hMin || (rMin == hMin && rPat > hPat):
		return fmt.Errorf("sdkVersion %s is newer than SDK %s", required, Version)
	}
	return nil
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
