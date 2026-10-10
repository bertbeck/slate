package workspaces

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"slate/internal/common"
)

// Handler serves /workspaces.
type Handler struct{ svc *Service }

// NewHandler builds the handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// POST /workspaces
func (h *Handler) Create(c *gin.Context) {
	var req struct {
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.ErrBadRequest("send a JSON body with a name"))
		return
	}
	w, err := h.svc.Create(common.UserIDFrom(c), req.Name)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.Created(c, w)
}

// GET /workspaces
func (h *Handler) List(c *gin.Context) {
	ws, err := h.svc.ForUser(common.UserIDFrom(c))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.List(c, ws)
}

// GET /workspaces/:ws
func (h *Handler) Get(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	w, err := h.svc.repo.Workspace(a.WorkspaceID.String())
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, WorkspaceDTO{Workspace: *w, Role: a.Role})
}

// PATCH /workspaces/:ws
func (h *Handler) Update(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	var req struct {
		Name            *string `json:"name"`
		SlackWebhookURL *string `json:"slack_webhook_url"`
		DigestHour      *int    `json:"digest_hour"`
		Timezone        *string `json:"timezone"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.ErrBadRequest("send a JSON body"))
		return
	}
	w, err := h.svc.Update(a, SettingsPatch{Name: req.Name, SlackWebhookURL: req.SlackWebhookURL, DigestHour: req.DigestHour, Timezone: req.Timezone})
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, WorkspaceDTO{Workspace: *w, Role: a.Role})
}

// DELETE /workspaces/:ws?confirm=slug
func (h *Handler) Delete(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	if err := h.svc.Delete(a, c.Query("confirm")); err != nil {
		common.Fail(c, err)
		return
	}
	common.NoContent(c)
}

// GET /workspaces/:ws/members
func (h *Handler) Members(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	m, err := h.svc.Members(a)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.List(c, m)
}

// PATCH /workspaces/:ws/members/:user
func (h *Handler) SetRole(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	uid, err := common.ParseUUID(c.Param("user"), "user")
	if err != nil {
		common.Fail(c, err)
		return
	}
	var req struct {
		Role string `json:"role"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.ErrBadRequest("send {role}"))
		return
	}
	if err := h.svc.SetRole(a, uid, req.Role); err != nil {
		common.Fail(c, err)
		return
	}
	common.NoContent(c)
}

// DELETE /workspaces/:ws/members/:user
func (h *Handler) Remove(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	uid, err := common.ParseUUID(c.Param("user"), "user")
	if err != nil {
		common.Fail(c, err)
		return
	}
	if err := h.svc.Remove(a, uid); err != nil {
		common.Fail(c, err)
		return
	}
	common.NoContent(c)
}

// POST /workspaces/:ws/invitations
func (h *Handler) Invite(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	var req InviteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.ErrBadRequest("send {emails:[...], role}"))
		return
	}
	out, err := h.svc.Invite(a, req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.Created(c, common.ListResponse{Data: out})
}

// GET /workspaces/:ws/invitations
func (h *Handler) Invitations(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	out, err := h.svc.Invitations(a)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.List(c, out)
}

// POST /workspaces/:ws/invitations/:id/resend
func (h *Handler) Resend(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	id, err := common.ParseUUID(c.Param("id"), "id")
	if err != nil {
		common.Fail(c, err)
		return
	}
	out, err := h.svc.Resend(a, id)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, out)
}

// DELETE /workspaces/:ws/invitations/:id
func (h *Handler) Revoke(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	id, err := common.ParseUUID(c.Param("id"), "id")
	if err != nil {
		common.Fail(c, err)
		return
	}
	if err := h.svc.Revoke(a, id); err != nil {
		common.Fail(c, err)
		return
	}
	common.NoContent(c)
}

var _ = uuid.Nil
