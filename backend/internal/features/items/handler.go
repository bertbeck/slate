package items

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"slate/internal/common"
	"slate/internal/features/projects"
)

// Handler serves the item endpoints.
type Handler struct {
	svc      *Service
	projects *projects.Service
}

// NewHandler builds the handler.
func NewHandler(svc *Service, p *projects.Service) *Handler { return &Handler{svc: svc, projects: p} }

func csv(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseFilter(c *gin.Context) Filter {
	f := Filter{
		Status: csv(c.Query("status")), Kind: csv(c.Query("kind")), Priority: csv(c.Query("priority")),
		Assignee: c.Query("assignee"), Reporter: c.Query("reporter"), Sprint: c.Query("sprint"), Label: c.Query("label"),
		Section: c.Query("section"), Q: c.Query("q"), Parent: c.Query("parent"), Triage: c.Query("triage"),
		Sort: c.Query("sort"), Dir: c.Query("dir"),
	}
	if v := c.Query("blocked"); v != "" {
		b := v == "true"
		f.Blocked = &b
	}
	if v := c.Query("needs_verification"); v != "" {
		b := v == "true"
		f.NeedsVerification = &b
	}
	if t, err := common.ParseDate(c.Query("due_before")); c.Query("due_before") != "" && err == nil {
		f.DueBefore = &t
	}
	if t, err := common.ParseDate(c.Query("due_after")); c.Query("due_after") != "" && err == nil {
		f.DueAfter = &t
	}
	return f
}

// GET /projects/:p/items
func (h *Handler) List(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	page := common.ParsePagination(c)
	out, pg, err := h.svc.List(a, c.Param("p"), parseFilter(c), page)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.Paged(c, out, pg)
}

// POST /projects/:p/items
func (h *Handler) Create(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	p, err := h.projects.Authorize(a, c.Param("p"), projects.PermComment)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var req CreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.ErrBadRequest("send {title, kind?, …}"))
		return
	}
	req.Source = SourceApp
	if a.TokenID != nil {
		req.Source = SourceAPI
	}
	out, err := h.svc.Create(a, p, req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.Created(c, out)
}

// POST /projects/:p/items/quick
func (h *Handler) Quick(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	p, err := h.projects.Authorize(a, c.Param("p"), projects.PermComment)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var req struct {
		Text   string `json:"text"`
		DryRun bool   `json:"dry_run"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.ErrBadRequest("send {text}"))
		return
	}
	out, err := h.svc.QuickAdd(a, p, req.Text, req.DryRun)
	if err != nil {
		common.Fail(c, err)
		return
	}
	if out.Item != nil {
		common.Created(c, out)
		return
	}
	common.OK(c, out)
}

// POST /projects/:p/items/bulk
func (h *Handler) Bulk(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	var req BulkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.ErrBadRequest("send {keys:[...], patch:{...}}"))
		return
	}
	out, err := h.svc.Bulk(a, req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.List(c, out)
}

// GET /items/:key
func (h *Handler) Get(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	out, err := h.svc.Detail(a, c.Param("key"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, out)
}

// PATCH /items/:key
func (h *Handler) Update(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	var patch map[string]json.RawMessage
	if err := c.ShouldBindJSON(&patch); err != nil {
		common.Fail(c, common.ErrBadRequest("send a JSON object of fields to change"))
		return
	}
	out, err := h.svc.Update(a, c.Param("key"), patch)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, out)
}

// DELETE /items/:key
func (h *Handler) Delete(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	if err := h.svc.Delete(a, c.Param("key")); err != nil {
		common.Fail(c, err)
		return
	}
	common.NoContent(c)
}

// POST /items/:key/move
func (h *Handler) Move(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	var req MoveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.ErrBadRequest("send {status, index?}"))
		return
	}
	out, err := h.svc.Move(a, c.Param("key"), req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, out)
}

func (h *Handler) simple(fn func(a *common.Actor, key string) (*ItemDTO, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		a, _ := common.ActorFrom(c)
		out, err := fn(a, c.Param("key"))
		if err != nil {
			common.Fail(c, err)
			return
		}
		common.OK(c, out)
	}
}

// POST /items/:key/triage
func (h *Handler) Triage(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	var req TriageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.ErrBadRequest("send {action: accept|later|decline, reason?, kind?}"))
		return
	}
	out, err := h.svc.Triage(a, c.Param("key"), req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, out)
}

func (h *Handler) watch(on bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		a, _ := common.ActorFrom(c)
		if err := h.svc.Watch(a, c.Param("key"), on); err != nil {
			common.Fail(c, err)
			return
		}
		common.NoContent(c)
	}
}

// GET /items/:key/comments
func (h *Handler) Comments(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	out, err := h.svc.Comments(a, c.Param("key"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.List(c, out)
}

// POST /items/:key/comments
func (h *Handler) AddComment(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	var req struct {
		Body string `json:"body"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.ErrBadRequest("send {body}"))
		return
	}
	out, err := h.svc.AddComment(a, c.Param("key"), req.Body)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.Created(c, out)
}

// PATCH /items/:key/comments/:id
func (h *Handler) EditComment(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	id, err := common.ParseUUID(c.Param("id"), "id")
	if err != nil {
		common.Fail(c, err)
		return
	}
	var req struct {
		Body string `json:"body"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.ErrBadRequest("send {body}"))
		return
	}
	out, err := h.svc.EditComment(a, c.Param("key"), id, req.Body)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, out)
}

// DELETE /items/:key/comments/:id
func (h *Handler) DeleteComment(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	id, err := common.ParseUUID(c.Param("id"), "id")
	if err != nil {
		common.Fail(c, err)
		return
	}
	if err := h.svc.DeleteComment(a, c.Param("key"), id); err != nil {
		common.Fail(c, err)
		return
	}
	common.NoContent(c)
}

// POST /items/:key/attachments (multipart "file")
func (h *Handler) Upload(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxAttachmentBytes+(1<<20))
	fh, err := c.FormFile("file")
	if err != nil {
		common.Fail(c, common.ErrBadRequest("send the file in a multipart field called 'file'"))
		return
	}
	out, err := h.svc.Upload(a, c.Param("key"), fh)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.Created(c, out)
}

// DELETE /attachments/:id
func (h *Handler) DeleteAttachment(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	id, err := common.ParseUUID(c.Param("id"), "id")
	if err != nil {
		common.Fail(c, err)
		return
	}
	if err := h.svc.DeleteAttachment(a, id); err != nil {
		common.Fail(c, err)
		return
	}
	common.NoContent(c)
}

// GET /files/:id?exp=&sig=  (public, signed)
func (h *Handler) File(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		common.Fail(c, common.ErrNotFound("file not found"))
		return
	}
	if err := h.svc.ServeFile(c.Writer, c.Request, id); err != nil {
		common.Fail(c, err)
	}
}

// GET /projects/:p/activity
func (h *Handler) Activity(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	page := common.ParsePagination(c)
	out, pg, err := h.svc.ProjectActivity(a, c.Param("p"), page)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.Paged(c, out, pg)
}

// GET /search?q=
func (h *Handler) Search(c *gin.Context) {
	a, _ := common.ActorFrom(c)
	out, err := h.svc.Search(a, c.Query("q"), common.QueryInt(c, "limit", 30))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.List(c, out)
}
