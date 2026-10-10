package workspaces

import "github.com/gin-gonic/gin"

// Register mounts the workspace list/create routes on the API group and the
// per-workspace routes on the scoped group (…/workspaces/:ws).
func Register(api *gin.RouterGroup, scoped *gin.RouterGroup, required, rejectTokens gin.HandlerFunc, h *Handler) {
	api.POST("/workspaces", required, rejectTokens, h.Create)
	api.GET("/workspaces", required, h.List)

	scoped.GET("", h.Get)
	scoped.PATCH("", h.Update)
	scoped.DELETE("", rejectTokens, h.Delete)
	scoped.GET("/members", h.Members)
	scoped.PATCH("/members/:user", rejectTokens, h.SetRole)
	scoped.DELETE("/members/:user", rejectTokens, h.Remove)
	scoped.POST("/invitations", rejectTokens, h.Invite)
	scoped.GET("/invitations", h.Invitations)
	scoped.POST("/invitations/:id/resend", rejectTokens, h.Resend)
	scoped.DELETE("/invitations/:id", rejectTokens, h.Revoke)
}
