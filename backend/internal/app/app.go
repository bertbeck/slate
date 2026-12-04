// Package app builds the HTTP router from the configured services. It exists
// so main and the integration tests share one wiring.
package app

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"slate/internal/common"
	"slate/internal/config"
	"slate/internal/events"
	"slate/internal/features/auth"
	"slate/internal/features/digest"
	"slate/internal/features/items"
	"slate/internal/features/notifications"
	"slate/internal/features/projects"
	"slate/internal/features/sprints"
	"slate/internal/features/tokens"
	"slate/internal/features/users"
	"slate/internal/features/workspaces"
	"slate/internal/mail"
	"slate/internal/middleware"
	"slate/internal/plugins"
)

// App is the wired application.
type App struct {
	Router *gin.Engine
	Cfg    *config.Config
	DB     *gorm.DB

	Auth       *auth.Service
	Workspaces *workspaces.Service
	Projects   *projects.Service
	Items      *items.Service
	Sprints    *sprints.Service
	Notif      *notifications.Service
	Mailer     mail.Mailer
	Users      *users.Service
	Digest     *digest.Service
	Events     *events.Bus
	Plugins    *plugins.Registry
	stop       context.CancelFunc
}

// New wires every feature.
func New(cfg *config.Config, db *gorm.DB, mailer mail.Mailer) *App {
	app := &App{Cfg: cfg, DB: db, Mailer: mailer}

	userRepo := users.NewRepository(db)
	app.Users = users.NewService(userRepo)
	app.Notif = notifications.NewService(db)
	wsRepo := workspaces.NewRepository(db)
	app.Workspaces = workspaces.NewService(wsRepo, app.Users, mailer, cfg, app.Notif)
	app.Projects = projects.NewService(db, userRepo)
	app.Workspaces.SetProjectAdder(app.Projects)
	app.Items = items.NewService(db, app.Projects, userRepo, app.Workspaces, app.Notif, cfg)
	app.Sprints = sprints.NewService(db, app.Projects, app.Items)
	if len(cfg.Plugins) > 0 {
		// Events exist only for plugins in v0.1; with none enabled, nothing is emitted.
		app.Events = events.NewBus(slog.Default())
		app.Items.SetEvents(app.Events)
		app.Sprints.SetEvents(app.Events)
	}
	tokenSvc := tokens.NewService(db)

	authRepo := auth.NewRepository(db)
	issuer := auth.NewTokenIssuer(cfg.JWTSecret)
	app.Auth = auth.NewService(authRepo, app.Users, issuer, mailer, auth.NewGoogleVerifier(cfg.GoogleClientID), cfg)
	for _, e := range []auth.AccountEraser{app.Workspaces, app.Notif} {
		app.Auth.RegisterEraser(e)
	}
	for _, e := range []auth.AccountExporter{app.Workspaces, app.Items} {
		app.Auth.RegisterExporter(e)
	}
	authRepo.PurgeExpired()

	if !cfg.IsDev() {
		gin.SetMode(gin.ReleaseMode)
	} else {
		gin.SetMode(gin.TestMode)
	}
	r := gin.New()
	r.RedirectTrailingSlash = true
	r.Use(middleware.RequestID(), middleware.Logger(), middleware.Recovery(),
		middleware.CORS(cfg.CORSOrigins), middleware.DeviceID())
	app.Router = r

	authMW := middleware.NewAuth(issuer, tokenSvc, userRepo)
	required := authMW.Required()
	rejectTokens := middleware.RejectTokens()
	magicLimiter := middleware.NewRateLimiter("magic-link", 10, time.Minute)

	api := r.Group("/api/v1")
	health := func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "version": config.Version, "env": cfg.Env, "time": time.Now().UTC()})
	}
	api.GET("/health", health)
	r.GET("/health", health)

	me := auth.Register(api, auth.Deps{Handler: auth.NewHandler(app.Auth, app.Workspaces), Required: required, RateLimit: magicLimiter.Middleware()})
	notifications.Register(me, app.Notif)

	scoped := api.Group("/workspaces/:ws", required, middleware.WorkspaceScope(app.Workspaces))
	workspaces.Register(api, scoped, required, rejectTokens, workspaces.NewHandler(app.Workspaces))
	tokens.Register(scoped, tokenSvc, rejectTokens)
	projects.Register(scoped, projects.NewHandler(app.Projects))
	items.Register(api, scoped, items.NewHandler(app.Items, app.Projects))
	sprints.Register(scoped, sprints.NewHandler(app.Sprints))

	app.Extend(api, scoped, required)
	if app.Events != nil {
		app.Plugins = plugins.Load(context.Background(), cfg.Plugins, plugins.Deps{
			DB: db, Items: app.Items, Projects: app.Projects, Workspaces: app.Workspaces,
			Bus: app.Events, Logger: slog.Default(),
		})
		app.Plugins.Mount(scoped)
	}
	serveWeb(r, cfg)
	return app
}

// serveWeb serves a built Flutter web app (WEB_DIR) with SPA fallback.
func serveWeb(r *gin.Engine, cfg *config.Config) {
	if cfg.WebDir == "" {
		return
	}
	dir := cfg.WebDir
	r.NoRoute(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			common.Fail(c, common.ErrNotFound("no such endpoint"))
			return
		}
		p := filepath.Join(dir, filepath.Clean("/"+c.Request.URL.Path))
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			c.File(p)
			return
		}
		c.File(filepath.Join(dir, "index.html"))
	})
}
