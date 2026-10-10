package sprints

import (
	"github.com/gin-gonic/gin"

	"slate/internal/common"
)

// Handler serves the sprint endpoints.
type Handler struct{ svc *Service }

// NewHandler builds the handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) ListProject(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	out, err := h.svc.ListForProject(a, c.Param("p"), c.Query("state"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.List(c, out)
}

func (h *Handler) ListWorkspace(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	out, err := h.svc.ListWorkspace(a, c.Query("state"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.List(c, out)
}

func (h *Handler) create(ref func(*gin.Context) string) gin.HandlerFunc {
	return func(c *gin.Context) {
		a, _ := common.ActorFrom(c)
		var req CreateRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			common.Fail(c, common.ErrBadRequest("send {name?, goal?, start_date?, end_date? | days?}"))
			return
		}
		out, err := h.svc.Create(a, ref(c), req)
		if err != nil {
			common.Fail(c, err)
			return
		}
		common.Created(c, out)
	}
}

func (h *Handler) Get(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	id, err := common.ParseUUID(c.Param("id"), "id")
	if err != nil {
		common.Fail(c, err)
		return
	}
	out, err := h.svc.Get(a, id)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, out)
}

func (h *Handler) Update(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	id, err := common.ParseUUID(c.Param("id"), "id")
	if err != nil {
		common.Fail(c, err)
		return
	}
	var patch map[string]any
	if err := c.ShouldBindJSON(&patch); err != nil {
		common.Fail(c, common.ErrBadRequest("send a JSON object"))
		return
	}
	out, err := h.svc.Update(a, id, patch)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, out)
}

func (h *Handler) Delete(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	id, err := common.ParseUUID(c.Param("id"), "id")
	if err != nil {
		common.Fail(c, err)
		return
	}
	if err := h.svc.Delete(a, id); err != nil {
		common.Fail(c, err)
		return
	}
	common.NoContent(c)
}

func (h *Handler) Start(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	id, err := common.ParseUUID(c.Param("id"), "id")
	if err != nil {
		common.Fail(c, err)
		return
	}
	out, err := h.svc.Start(a, id)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, out)
}

func (h *Handler) Close(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	id, err := common.ParseUUID(c.Param("id"), "id")
	if err != nil {
		common.Fail(c, err)
		return
	}
	var req CloseRequest
	_ = c.ShouldBindJSON(&req) // body is optional
	out, err := h.svc.Close(a, id, req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, out)
}

func (h *Handler) Velocity(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	out, err := h.svc.Velocity(a, c.Param("p"), common.QueryInt(c, "n", 8))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, out)
}

// Register mounts sprint routes on the workspace-scoped group.
func Register(scoped *gin.RouterGroup, h *Handler) {
	scoped.GET("/projects/:p/sprints", h.ListProject)
	scoped.POST("/projects/:p/sprints", h.create(func(c *gin.Context) string { return c.Param("p") }))
	scoped.GET("/projects/:p/velocity", h.Velocity)
	scoped.GET("/sprints", h.ListWorkspace)
	scoped.POST("/sprints", h.create(func(*gin.Context) string { return "" }))
	scoped.GET("/sprints/:id", h.Get)
	scoped.PATCH("/sprints/:id", h.Update)
	scoped.DELETE("/sprints/:id", h.Delete)
	scoped.POST("/sprints/:id/start", h.Start)
	scoped.POST("/sprints/:id/close", h.Close)
}
