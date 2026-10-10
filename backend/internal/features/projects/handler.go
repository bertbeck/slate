package projects

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"slate/internal/common"
)

// Handler serves /projects and /labels.
type Handler struct{ svc *Service }

// NewHandler builds the handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) List(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	out, err := h.svc.List(a, c.Query("status"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.List(c, out)
}

func (h *Handler) Create(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	var req CreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.ErrBadRequest("send {name, key?, …}"))
		return
	}
	out, err := h.svc.Create(a, req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.Created(c, out)
}

func (h *Handler) Get(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	out, err := h.svc.Get(a, c.Param("p"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, out)
}

func (h *Handler) Update(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	var patch map[string]any
	if err := c.ShouldBindJSON(&patch); err != nil {
		common.Fail(c, common.ErrBadRequest("send a JSON object"))
		return
	}
	out, err := h.svc.Update(a, c.Param("p"), patch)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, out)
}

func (h *Handler) Delete(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	if err := h.svc.Delete(a, c.Param("p"), c.Query("confirm")); err != nil {
		common.Fail(c, err)
		return
	}
	common.NoContent(c)
}

func (h *Handler) Members(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	out, err := h.svc.Members(a, c.Param("p"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.List(c, out)
}

func (h *Handler) AddMember(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	var req struct {
		UserID uuid.UUID `json:"user_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.ErrBadRequest("send {user_id}"))
		return
	}
	if err := h.svc.GrantMember(a, c.Param("p"), req.UserID); err != nil {
		common.Fail(c, err)
		return
	}
	common.NoContent(c)
}

func (h *Handler) RemoveMember(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	uid, err := common.ParseUUID(c.Param("user"), "user")
	if err != nil {
		common.Fail(c, err)
		return
	}
	if err := h.svc.RevokeMember(a, c.Param("p"), uid); err != nil {
		common.Fail(c, err)
		return
	}
	common.NoContent(c)
}

func (h *Handler) Intake(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.ErrBadRequest("send {enabled}"))
		return
	}
	out, err := h.svc.SetIntake(a, c.Param("p"), req.Enabled)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, out)
}

// --- labels ---

func (h *Handler) Labels(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	out, err := h.svc.Labels(a)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.List(c, out)
}

func (h *Handler) CreateLabel(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	var req struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.ErrBadRequest("send {name, color?}"))
		return
	}
	out, err := h.svc.CreateLabel(a, req.Name, req.Color)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.Created(c, out)
}

func (h *Handler) UpdateLabel(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	id, err := common.ParseUUID(c.Param("id"), "id")
	if err != nil {
		common.Fail(c, err)
		return
	}
	var req struct {
		Name  *string `json:"name"`
		Color *string `json:"color"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.ErrBadRequest("send {name?, color?}"))
		return
	}
	out, err := h.svc.UpdateLabel(a, id, req.Name, req.Color)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, out)
}

func (h *Handler) DeleteLabel(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	id, err := common.ParseUUID(c.Param("id"), "id")
	if err != nil {
		common.Fail(c, err)
		return
	}
	if err := h.svc.DeleteLabel(a, id); err != nil {
		common.Fail(c, err)
		return
	}
	common.NoContent(c)
}
