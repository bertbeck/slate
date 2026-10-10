package auth

import (
	"github.com/gin-gonic/gin"
)

// Deps is everything the auth routes need.
type Deps struct {
	Handler   *Handler
	Required  gin.HandlerFunc
	RateLimit gin.HandlerFunc // applied to magic-link issuing
}

// Register mounts /auth, /me and /invitations on the API group and returns the
// /me group so other features (notifications) can attach.
func Register(r *gin.RouterGroup, deps Deps) *gin.RouterGroup {
	h := deps.Handler
	grp := r.Group("/auth")
	{
		issue := grp.Group("/magic-link")
		if deps.RateLimit != nil {
			issue.Use(deps.RateLimit)
		}
		issue.POST("", h.RequestMagicLink)
		grp.POST("/verify", h.Verify)
		grp.POST("/google", h.Google)
		grp.POST("/logout", deps.Required, h.Logout)
	}
	me := r.Group("/me", deps.Required)
	me.GET("", h.Me)
	me.PATCH("", h.UpdateMe)
	me.GET("/export", h.Export)
	me.DELETE("", h.DeleteMe)

	r.GET("/invitations/preview", h.InvitePreview)
	r.POST("/invitations/accept", deps.Required, h.InviteAccept)
	return me
}
