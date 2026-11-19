// Package intake is the public, token-guarded suggestion/issue form.
package intake

import (
	"mime/multipart"
	"net/http"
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
			Title       string `json:"title" form:"title"`
			Description string `json:"description" form:"description"`
			Kind        string `json:"kind" form:"kind"`
			Name        string `json:"name" form:"name"`
			Email       string `json:"email" form:"email"`
			Website     string `json:"website" form:"website"` // honeypot
		}
		// The form sends JSON, or multipart when a screenshot or file is attached (one file, 10 MB).
		var file *multipart.FileHeader
		var bindErr error
		if strings.HasPrefix(c.ContentType(), "multipart/") {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, items.MaxAttachmentBytes+1<<20)
			bindErr = c.ShouldBind(&req)
			if bindErr == nil {
				file, _ = c.FormFile("file")
			}
		} else {
			bindErr = c.ShouldBindJSON(&req)
		}
		if bindErr != nil || strings.TrimSpace(req.Title) == "" {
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
		it, err := is.Create(a, p, items.CreateRequest{Kind: kind, Title: req.Title, Description: desc, Source: items.SourceForm})
		if err != nil {
			common.Fail(c, err)
			return
		}
		if file != nil {
			if _, err := is.Upload(a, it.Key, file); err != nil {
				common.Fail(c, err) // the suggestion is saved; say why the file was not
				return
			}
		}
		common.Created(c, gin.H{"ok": true})
	})
}
