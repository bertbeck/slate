package app

import (
	"github.com/gin-gonic/gin"

	"slate/internal/features/dashboard"
	"slate/internal/features/digest"
	"slate/internal/features/exports"
	"slate/internal/features/imports"
	"slate/internal/features/intake"
)

// Extend mounts the features added after the core.
func (a *App) Extend(api, scoped *gin.RouterGroup, required gin.HandlerFunc) {
	dashboard.Register(scoped, dashboard.NewService(a.DB, a.Items, a.Projects, a.Sprints))
	exports.Register(scoped, exports.NewService(a.DB, a.Projects, a.Items))
	imports.Register(scoped, imports.NewService(a.DB, a.Projects, a.Items))
	a.Digest = digest.NewService(a.DB, a.Mailer, a.Cfg)
	digest.Register(scoped, a.Digest)
	intake.Register(api, a.Projects, a.Items)
}
