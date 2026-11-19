// Package middleware holds the cross-cutting HTTP concerns: CORS, request ids,
// device ids, authentication (JWT or personal API token) and workspace scoping.
package middleware

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"slate/internal/common"
	"slate/internal/features/tokens"
	"slate/internal/features/users"
	"slate/internal/features/workspaces"
)

// CORS configures cross-origin access. `*` (the dev default) allows anything.
func CORS(origins []string) gin.HandlerFunc {
	cfg := cors.Config{
		AllowMethods:     []string{"GET", "POST", "PATCH", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization", "X-Device-Id", "X-Request-Id"},
		ExposeHeaders:    []string{"X-Request-Id", "Content-Disposition"},
		AllowCredentials: false,
		MaxAge:           12 * time.Hour,
	}
	if len(origins) == 1 && origins[0] == "*" {
		cfg.AllowAllOrigins = true
	} else {
		cfg.AllowOrigins = origins
	}
	return cors.New(cfg)
}

// RequestID assigns (or echoes) an X-Request-Id for every request.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader("X-Request-Id")
		if id == "" {
			id = uuid.NewString()
		}
		c.Set(common.RequestIDKey, id)
		c.Writer.Header().Set("X-Request-Id", id)
		c.Next()
	}
}

// Logger emits a structured line per request.
func Logger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		attrs := []any{
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
			"request_id", c.GetString(common.RequestIDKey),
		}
		switch {
		case c.Writer.Status() >= 500:
			slog.Error("request", attrs...)
		case c.Writer.Status() >= 400:
			slog.Warn("request", attrs...)
		default:
			slog.Info("request", attrs...)
		}
	}
}

// Recovery converts panics into a 500 in the canonical error envelope.
func Recovery() gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, err any) {
		slog.Error("panic recovered", "err", err, "path", c.Request.URL.Path,
			"request_id", c.GetString(common.RequestIDKey))
		common.Fail(c, common.ErrInternal("something went wrong on our side"))
	})
}

// DeviceID captures the X-Device-Id header.
func DeviceID() gin.HandlerFunc {
	return func(c *gin.Context) {
		if id := strings.TrimSpace(c.GetHeader("X-Device-Id")); id != "" {
			if len(id) > 100 {
				id = id[:100]
			}
			c.Set(common.DeviceIDKey, id)
		}
		c.Next()
	}
}

// TokenParser verifies a JWT and yields the user id it belongs to.
type TokenParser interface {
	ParseUserID(token string) (uuid.UUID, error)
}

// TokenResolver resolves a personal API token.
type TokenResolver interface {
	Resolve(raw string) (*tokens.Info, error)
}

// Auth builds the authentication middlewares.
type Auth struct {
	jwt   TokenParser
	api   TokenResolver
	users *users.Repository
}

// NewAuth wires the auth middleware.
func NewAuth(jwt TokenParser, api TokenResolver, userRepo *users.Repository) *Auth {
	return &Auth{jwt: jwt, api: api, users: userRepo}
}

// Required rejects the request with 401 unless a valid credential is present.
func (a *Auth) Required() gin.HandlerFunc {
	return func(c *gin.Context) {
		a.populate(c)
		if common.UserIDFrom(c) == uuid.Nil {
			common.Fail(c, common.ErrUnauthorized("sign in to do that"))
			return
		}
		c.Next()
	}
}

func (a *Auth) populate(c *gin.Context) {
	header := c.GetHeader("Authorization")
	parts := strings.SplitN(header, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return
	}
	raw := strings.TrimSpace(parts[1])
	var userID uuid.UUID
	if strings.HasPrefix(raw, tokens.Prefix) {
		info, err := a.api.Resolve(raw)
		if err != nil {
			return
		}
		userID = info.UserID
		c.Set(common.TokenKey, info)
	} else {
		id, err := a.jwt.ParseUserID(raw)
		if err != nil {
			return
		}
		userID = id
	}
	u, err := a.users.ByID(userID)
	if err != nil {
		return
	}
	c.Set(common.UserKey, u)
	c.Set(common.UserIDKey, u.ID)
}

// ViaToken reports whether the request authenticated with an API token.
func ViaToken(c *gin.Context) *tokens.Info {
	if v, ok := c.Get(common.TokenKey); ok {
		if t, ok := v.(*tokens.Info); ok {
			return t
		}
	}
	return nil
}

// RejectTokens refuses API-token callers (used on token/invitation management).
func RejectTokens() gin.HandlerFunc {
	return func(c *gin.Context) {
		if ViaToken(c) != nil {
			common.Fail(c, common.ErrForbidden("API tokens cannot do that — sign in as a person"))
			return
		}
		c.Next()
	}
}

// WorkspaceScope resolves :ws, checks membership, applies API-token limits and
// stores the common.Actor for handlers.
func WorkspaceScope(svc *workspaces.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := common.UserIDFrom(c)
		_, actor, err := svc.Scope(c.Param("ws"), userID)
		if err != nil {
			common.Fail(c, err)
			return
		}
		if t := ViaToken(c); t != nil {
			if t.WorkspaceID != actor.WorkspaceID {
				common.Fail(c, common.ErrForbidden("this API token belongs to a different workspace"))
				return
			}
			if (t.Scope == tokens.ScopeRead || t.Scope == tokens.ScopeAgent) && c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
				if t.Scope == tokens.ScopeAgent {
					common.Fail(c, common.ErrForbidden("agent tokens cannot make changes yet"))
				} else {
					common.Fail(c, common.ErrForbidden("this API token is read-only"))
				}
				return
			}
			id := t.ID
			actor.TokenID = &id
			actor.TokenName = t.Name
		}
		c.Set(common.ActorKey, actor)
		c.Next()
	}
}

// CurrentUser returns the authenticated user, or nil.
func CurrentUser(c *gin.Context) *users.User {
	if v, ok := c.Get(common.UserKey); ok {
		if u, ok := v.(*users.User); ok {
			return u
		}
	}
	return nil
}
