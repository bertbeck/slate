package projects

import "github.com/gin-gonic/gin"

// Register mounts project and label routes on the workspace-scoped group.
func Register(scoped *gin.RouterGroup, h *Handler) {
	scoped.GET("/projects", h.List)
	scoped.POST("/projects", h.Create)
	scoped.GET("/projects/:p", h.Get)
	scoped.PATCH("/projects/:p", h.Update)
	scoped.DELETE("/projects/:p", h.Delete)
	scoped.GET("/projects/:p/members", h.Members)
	scoped.POST("/projects/:p/members", h.AddMember)
	scoped.DELETE("/projects/:p/members/:user", h.RemoveMember)
	scoped.POST("/projects/:p/intake", h.Intake)

	scoped.GET("/labels", h.Labels)
	scoped.POST("/labels", h.CreateLabel)
	scoped.PATCH("/labels/:id", h.UpdateLabel)
	scoped.DELETE("/labels/:id", h.DeleteLabel)
}
