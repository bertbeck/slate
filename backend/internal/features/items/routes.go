package items

import "github.com/gin-gonic/gin"

// Register mounts item routes on the workspace-scoped group; files go on the open API group.
func Register(api, scoped *gin.RouterGroup, h *Handler) {
	api.GET("/files/:id", h.File)

	scoped.GET("/projects/:p/items", h.List)
	scoped.POST("/projects/:p/items", h.Create)
	scoped.POST("/projects/:p/items/quick", h.Quick)
	scoped.POST("/projects/:p/items/bulk", h.Bulk)
	scoped.GET("/projects/:p/activity", h.Activity)

	scoped.GET("/items/:key", h.Get)
	scoped.PATCH("/items/:key", h.Update)
	scoped.DELETE("/items/:key", h.Delete)
	scoped.POST("/items/:key/move", h.Move)
	scoped.POST("/items/:key/verify", h.simple(h.svc.Verify))
	scoped.POST("/items/:key/vote", h.simple(h.svc.Vote))
	scoped.POST("/items/:key/keep", h.simple(h.svc.Keep))
	scoped.DELETE("/items/:key/vote", h.simple(h.svc.Unvote))
	scoped.POST("/items/:key/triage", h.Triage)
	scoped.POST("/items/:key/watch", h.watch(true))
	scoped.DELETE("/items/:key/watch", h.watch(false))
	scoped.GET("/items/:key/comments", h.Comments)
	scoped.POST("/items/:key/comments", h.AddComment)
	scoped.PATCH("/items/:key/comments/:id", h.EditComment)
	scoped.DELETE("/items/:key/comments/:id", h.DeleteComment)
	scoped.POST("/items/:key/attachments", h.Upload)
	scoped.DELETE("/attachments/:id", h.DeleteAttachment)
	scoped.GET("/search", h.Search)
}
