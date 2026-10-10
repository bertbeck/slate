package tokens

import (
	"github.com/gin-gonic/gin"

	"slate/internal/common"
)

// Register mounts /workspaces/:ws/tokens. Tokens cannot manage tokens.
func Register(scoped *gin.RouterGroup, svc *Service, rejectTokens gin.HandlerFunc) {
	g := scoped.Group("/tokens", rejectTokens)
	g.GET("", func(c *gin.Context) {
		a, _ := common.ActorFrom(c)
		rows, err := svc.List(a)
		if err != nil {
			common.Fail(c, err)
			return
		}
		common.List(c, rows)
	})
	g.POST("", func(c *gin.Context) {
		a, _ := common.ActorFrom(c)
		var req struct {
			Name  string `json:"name"`
			Scope string `json:"scope"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			common.Fail(c, common.ErrBadRequest("send {name, scope}"))
			return
		}
		out, err := svc.Create(a, req.Name, req.Scope)
		if err != nil {
			common.Fail(c, err)
			return
		}
		common.Created(c, out)
	})
	g.DELETE("/:id", func(c *gin.Context) {
		a, _ := common.ActorFrom(c)
		id, err := common.ParseUUID(c.Param("id"), "id")
		if err != nil {
			common.Fail(c, err)
			return
		}
		if err := svc.Revoke(a, id); err != nil {
			common.Fail(c, err)
			return
		}
		common.NoContent(c)
	})
}
