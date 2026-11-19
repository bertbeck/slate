package auth

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"strings"

	"slate/internal/common"
	"slate/internal/features/users"
	"slate/internal/features/workspaces"
)

// Handler serves /auth and /me.
type Handler struct {
	svc *Service
	ws  *workspaces.Service
}

// NewHandler builds the auth handler.
func NewHandler(svc *Service, ws *workspaces.Service) *Handler { return &Handler{svc: svc, ws: ws} }

type sessionResponse struct {
	Token      string                    `json:"token"`
	User       *users.DTO                `json:"user"`
	Workspaces []workspaces.WorkspaceDTO `json:"workspaces"`
}

func (h *Handler) session(token string, u *users.User) (*sessionResponse, error) {
	ws, err := h.ws.ForUser(u.ID)
	if err != nil {
		return nil, err
	}
	if ws == nil {
		ws = []workspaces.WorkspaceDTO{}
	}
	return &sessionResponse{Token: token, User: users.ToDTO(u), Workspaces: ws}, nil
}

// POST /auth/magic-link
func (h *Handler) RequestMagicLink(c *gin.Context) {
	var req struct {
		Email string `json:"email"`
		Next  string `json:"next"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.ErrBadRequest("send a JSON body with an email field"))
		return
	}
	devLink, err := h.svc.RequestMagicLink(req.Email, req.Next)
	if err != nil {
		common.Fail(c, err)
		return
	}
	body := gin.H{"message": "Check your email"}
	if devLink != "" {
		body["dev_link"] = devLink
	}
	c.JSON(202, body)
}

// POST /auth/verify
func (h *Handler) Verify(c *gin.Context) {
	var req struct {
		Token string `json:"token"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.ErrBadRequest("send a JSON body with a token field"))
		return
	}
	token, user, err := h.svc.VerifyMagicLink(req.Token)
	if err != nil {
		common.Fail(c, err)
		return
	}
	out, err := h.session(token, user)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, out)
}

// POST /auth/google
func (h *Handler) Google(c *gin.Context) {
	var req struct {
		IDToken string `json:"id_token"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.ErrBadRequest("send a JSON body with an id_token field"))
		return
	}
	token, user, err := h.svc.SignInWithGoogle(req.IDToken)
	if err != nil {
		common.Fail(c, err)
		return
	}
	out, err := h.session(token, user)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, out)
}

// GET /me
func (h *Handler) Me(c *gin.Context) {
	u, err := h.svc.usersSvc.Get(common.UserIDFrom(c))
	if err != nil {
		common.Fail(c, err)
		return
	}
	out, err := h.session("", u)
	if err != nil {
		common.Fail(c, err)
		return
	}
	body := gin.H{"user": out.User, "workspaces": out.Workspaces}
	// Sliding session: every time the app opens it gets a fresh 30-day token,
	// so anyone who uses Slate at least monthly stays signed in. API tokens
	// (slate_...) are long-lived already and are left alone.
	if !strings.HasPrefix(strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer "), "slate_") {
		if t, err := h.svc.issuer.Issue(u.ID, u.Email); err == nil {
			body["token"] = t
		}
	}
	common.OK(c, body)
}

// PATCH /me
func (h *Handler) UpdateMe(c *gin.Context) {
	var req struct {
		Name        *string `json:"name"`
		AvatarURL   *string `json:"avatar_url"`
		Timezone    *string `json:"timezone"`
		DigestOptIn *bool   `json:"digest_opt_in"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.ErrBadRequest("send a JSON body"))
		return
	}
	u, err := h.svc.usersSvc.UpdateProfile(common.UserIDFrom(c), users.ProfilePatch{
		Name: req.Name, AvatarURL: req.AvatarURL, Timezone: req.Timezone, DigestOptIn: req.DigestOptIn})
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, users.ToDTO(u))
}

// GET /me/export
func (h *Handler) Export(c *gin.Context) {
	out, err := h.svc.Export(common.UserIDFrom(c))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, out)
}

// DELETE /me
func (h *Handler) DeleteMe(c *gin.Context) {
	// The export is taken first and returned, because nothing is left to export afterwards.
	id := common.UserIDFrom(c)
	out, err := h.svc.Export(id)
	if err != nil {
		common.Fail(c, err)
		return
	}
	if err := h.svc.DeleteAccount(id); err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, gin.H{"deleted": true, "export": out})
}

// POST /auth/logout — tokens are stateless, so this is a client-side drop.
func (h *Handler) Logout(c *gin.Context) { common.NoContent(c) }

// GET /invitations/preview?token=
func (h *Handler) InvitePreview(c *gin.Context) {
	p, err := h.ws.Preview(c.Query("token"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, p)
}

// POST /invitations/accept
func (h *Handler) InviteAccept(c *gin.Context) {
	var req struct {
		Token string `json:"token"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.ErrBadRequest("send a JSON body with a token field"))
		return
	}
	w, err := h.ws.Accept(common.UserIDFrom(c), req.Token)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, w)
}

var _ = uuid.Nil
