package plugins

import (
	"encoding/json"
	"io"
	"math"
	"net/http"

	"github.com/gin-gonic/gin"

	sdk "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"

	"slate/internal/common"
	"slate/internal/features/tokens"
	"slate/internal/middleware"
)

// maxBody caps a plugin request body.
const maxBody = 1 << 20

// Mount adds the plugin routes to the workspace-scoped group, so the core's
// sign-in and workspace checks run before any plugin code:
//
//	GET  /api/v1/workspaces/:ws/plugins                    enabled plugins + UI slots
//	GET  /api/v1/workspaces/:ws/plugins/:pid/_settings     settings schema + values
//	PUT  /api/v1/workspaces/:ws/plugins/:pid/_settings     save settings (admins)
//	ANY  /api/v1/workspaces/:ws/plugins/:pid/*rest         the plugin's own routes
func (r *Registry) Mount(scoped *gin.RouterGroup) {
	scoped.GET("/plugins", r.list)
	// One catch-all: gin cannot mix a static "_settings" segment with "*rest"
	// at the same level, so serve() routes "/_settings" itself.
	scoped.Any("/plugins/:pid/*rest", func(c *gin.Context) {
		if c.Param("rest") == "/_settings" {
			switch c.Request.Method {
			case http.MethodGet:
				r.getSettings(c)
			case http.MethodPut:
				if middleware.ViaToken(c) != nil {
					common.Fail(c, common.ErrForbidden("API tokens cannot change plugin settings — sign in as a person"))
					return
				}
				r.putSettings(c)
			default:
				common.Fail(c, common.ErrNotFound("no such endpoint"))
			}
			return
		}
		r.serve(c)
	})
}

type pluginInfo struct {
	ID       string        `json:"id"`
	Name     string        `json:"name"`
	Version  string        `json:"version"`
	UI       []sdk.UISlot  `json:"ui"`
	Settings []sdk.Setting `json:"settings"`
}

func (r *Registry) list(c *gin.Context) {
	out := make([]pluginInfo, 0, len(r.order))
	for _, id := range r.order {
		m := r.plugins[id].manifest
		out = append(out, pluginInfo{ID: m.ID, Name: m.Name, Version: m.Version, UI: nonNil(m.UI), Settings: nonNil(m.Settings)})
	}
	common.List(c, out)
}

func (r *Registry) find(c *gin.Context) (*loaded, *common.Actor, bool) {
	a, err := common.ActorFrom(c)
	if err != nil {
		common.Fail(c, err)
		return nil, nil, false
	}
	l, ok := r.plugins[c.Param("pid")]
	if !ok {
		common.Fail(c, common.ErrNotFound("no such plugin"))
		return nil, nil, false
	}
	return l, a, true
}

func (r *Registry) getSettings(c *gin.Context) {
	l, a, ok := r.find(c)
	if !ok {
		return
	}
	values, err := loadSettings(c.Request.Context(), r.deps, l.manifest, a.WorkspaceID)
	if err != nil {
		common.Fail(c, common.ErrInternal("could not load plugin settings"))
		return
	}
	common.OK(c, gin.H{"schema": nonNil(l.manifest.Settings), "values": values})
}

func (r *Registry) putSettings(c *gin.Context) {
	l, a, ok := r.find(c)
	if !ok {
		return
	}
	if !a.IsAdmin() {
		common.Fail(c, common.ErrForbidden("only workspace admins can change plugin settings"))
		return
	}
	var in map[string]any
	if err := json.NewDecoder(io.LimitReader(c.Request.Body, maxBody)).Decode(&in); err != nil {
		common.Fail(c, common.ErrBadRequest("send a JSON object of settings"))
		return
	}
	clean := map[string]any{}
	for k, v := range in {
		f, found := field(l.manifest, k)
		if !found {
			common.Fail(c, common.ErrBadRequest("unknown setting %q", k))
			return
		}
		val, ok := coerce(f.Type, v)
		if !ok {
			common.Fail(c, common.ErrBadRequest("setting %q must be a %s", k, f.Type))
			return
		}
		clean[k] = val
	}
	raw, _ := json.Marshal(clean)
	row := SettingsRow{PluginID: l.manifest.ID, WorkspaceID: a.WorkspaceID, Values: string(raw)}
	if err := r.deps.DB.Save(&row).Error; err != nil {
		common.Fail(c, common.ErrInternal("could not save plugin settings"))
		return
	}
	r.getSettings(c)
}

// serve hands the request to the plugin's own mux with the path made relative
// to the plugin prefix and the actor attached to the context.
func (r *Registry) serve(c *gin.Context) {
	l, a, ok := r.find(c)
	if !ok {
		return
	}
	// A read-only API token may only make GET requests to plugins.
	if info := middleware.ViaToken(c); info != nil && info.Scope == tokens.ScopeRead && c.Request.Method != http.MethodGet {
		common.Fail(c, common.ErrForbidden("this API token is read-only"))
		return
	}
	rest := c.Param("rest")
	if rest == "" {
		rest = "/"
	}
	req := c.Request.Clone(requestContext(c.Request.Context(), a))
	req.URL.Path, req.URL.RawPath = rest, ""
	req.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBody)
	defer func() {
		if rec := recover(); rec != nil {
			l.problem("route %s %s panicked: %v", c.Request.Method, rest, rec)
			if !c.Writer.Written() {
				common.Fail(c, common.ErrInternal("plugin error"))
			}
		}
	}()
	l.mux.ServeHTTP(c.Writer, req)
}

func field(m *sdk.Manifest, key string) (sdk.Setting, bool) {
	for _, f := range m.Settings {
		if f.Key == key {
			return f, true
		}
	}
	return sdk.Setting{}, false
}

// coerce checks a JSON value against a setting type.
func coerce(typ string, v any) (any, bool) {
	switch typ {
	case "string":
		s, ok := v.(string)
		return s, ok && len(s) <= 2000
	case "bool":
		b, ok := v.(bool)
		return b, ok
	case "int":
		f, ok := v.(float64)
		if !ok || f != math.Trunc(f) || math.Abs(f) > 1e9 {
			return nil, false
		}
		return int64(f), true
	}
	return nil, false
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
