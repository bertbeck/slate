// Package intake is the public, token-guarded suggestion/issue form.
package intake

import (
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"slate/internal/common"
	"slate/internal/features/items"
	"slate/internal/features/projects"
	"slate/internal/middleware"
)

// Register mounts GET/POST /intake/:token on the open API group.
func Register(api *gin.RouterGroup, ps *projects.Service, is *items.Service) {
	limiter := middleware.NewRateLimiter("intake", 10, time.Hour)
	g := api.Group("/intake")
	g.GET("/:token", func(c *gin.Context) {
		p, err := ps.ByIntakeToken(c.Param("token"))
		if err != nil {
			common.Fail(c, common.ErrNotFound("this form is not available"))
			return
		}
		common.OK(c, gin.H{"project_name": p.Name, "kinds": []string{"suggestion", "issue"}})
	})
	g.POST("/:token", limiter.IPMiddleware(), func(c *gin.Context) {
		p, err := ps.ByIntakeToken(c.Param("token"))
		if err != nil {
			common.Fail(c, common.ErrNotFound("this form is not available"))
			return
		}
		var req struct {
			Title       string `json:"title"`
			Description string `json:"description"`
			Kind        string `json:"kind"`
			Name        string `json:"name"`
			Email       string `json:"email"`
			Website     string `json:"website"` // honeypot
		}
		if c.ShouldBindJSON(&req) != nil || strings.TrimSpace(req.Title) == "" {
			common.Fail(c, common.ErrBadRequest("a title is required"))
			return
		}
		if req.Website != "" {
			common.Created(c, gin.H{"ok": true})
			return
		}
		kind := req.Kind
		if kind != items.KindIssue {
			kind = items.KindSuggestion
		}
		desc := req.Description
		if who := strings.TrimSpace(req.Name + " " + req.Email); who != "" {
			desc = strings.TrimSpace(desc + "\n\n— submitted by " + who)
		}
		a := &common.Actor{UserID: uuid.Nil, Name: "Intake form", WorkspaceID: p.WorkspaceID, Role: common.RoleOwner}
		_, err = is.Create(a, p, items.CreateRequest{Kind: kind, Title: req.Title, Description: desc, Source: items.SourceForm})
		if err != nil {
			common.Fail(c, err)
			return
		}
		common.Created(c, gin.H{"ok": true})
	})
}
