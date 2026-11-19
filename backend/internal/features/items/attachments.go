package items

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"slate/internal/common"
	"slate/internal/features/projects"
)

// MaxAttachmentBytes is the upload limit (10 MB).
const MaxAttachmentBytes = 10 << 20

var allowedExt = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true, ".pdf": true,
	".doc": true, ".docx": true, ".txt": true, ".md": true, ".csv": true, ".xlsx": true,
}

func (s *Service) sign(id uuid.UUID, exp int64) string {
	m := hmac.New(sha256.New, []byte(s.cfg.JWTSecret))
	fmt.Fprintf(m, "%s|%d", id, exp)
	return hex.EncodeToString(m.Sum(nil))
}

// SignedURL is a 24-hour link to a file that needs no Authorization header (so <img> works).
func (s *Service) SignedURL(id uuid.UUID) string {
	exp := time.Now().Add(24 * time.Hour).Unix()
	return fmt.Sprintf("/api/v1/files/%s?exp=%d&sig=%s", id, exp, s.sign(id, exp))
}

// AttachmentsFor lists the files on several items at once (used by the JSON export).
func (s *Service) AttachmentsFor(ids []uuid.UUID) map[uuid.UUID][]AttachmentDTO {
	out := map[uuid.UUID][]AttachmentDTO{}
	if len(ids) == 0 {
		return out
	}
	var rows []Attachment
	s.db.Where("item_id IN ?", ids).Order("created_at").Find(&rows)
	for _, r := range rows {
		out[r.ItemID] = append(out[r.ItemID], AttachmentDTO{ID: r.ID, Name: r.Name, Size: r.Size, Mime: r.Mime, URL: s.SignedURL(r.ID), CreatedAt: r.CreatedAt})
	}
	return out
}

func (s *Service) attachments(itemID uuid.UUID) []AttachmentDTO {
	var rows []Attachment
	s.db.Where("item_id = ?", itemID).Order("created_at").Find(&rows)
	out := make([]AttachmentDTO, len(rows))
	for i, r := range rows {
		out[i] = AttachmentDTO{ID: r.ID, Name: r.Name, Size: r.Size, Mime: r.Mime, URL: s.SignedURL(r.ID), CreatedAt: r.CreatedAt}
	}
	return out
}

// Upload stores a file against an item.
func (s *Service) Upload(a *common.Actor, key string, fh *multipart.FileHeader) (*AttachmentDTO, error) {
	it, _, err := s.ByKey(a, key, projects.PermComment)
	if err != nil {
		return nil, err
	}
	if fh.Size > MaxAttachmentBytes {
		return nil, common.ErrBadRequest("files can be up to 10 MB")
	}
	name := filepath.Base(strings.ReplaceAll(fh.Filename, "\\", "/"))
	ext := strings.ToLower(filepath.Ext(name))
	if !allowedExt[ext] {
		return nil, common.ErrBadRequest("that file type is not allowed (images, PDF, Word, Excel, text and CSV are)")
	}
	f, err := fh.Open()
	if err != nil {
		return nil, common.ErrBadRequest("could not read the upload")
	}
	defer f.Close()
	id := uuid.New()
	rel := filepath.Join(it.WorkspaceID.String(), it.ID.String(), id.String()+ext)
	full := filepath.Join(s.cfg.AttachmentsDir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return nil, common.ErrInternal("could not store the file")
	}
	out, err := os.Create(full)
	if err != nil {
		return nil, common.ErrInternal("could not store the file")
	}
	n, err := io.Copy(out, io.LimitReader(f, MaxAttachmentBytes+1))
	out.Close()
	if err != nil || n > MaxAttachmentBytes {
		os.Remove(full)
		return nil, common.ErrBadRequest("files can be up to 10 MB")
	}
	mime := fh.Header.Get("Content-Type")
	var uploader *uuid.UUID
	if a.UserID != uuid.Nil {
		uploader = &a.UserID // the public intake form has no user
	}
	att := &Attachment{ID: id, ItemID: it.ID, UploaderID: uploader, Name: name, Size: n, Mime: mime, Path: rel}
	if err := s.db.Create(att).Error; err != nil {
		os.Remove(full)
		return nil, common.ErrInternal("could not save the attachment")
	}
	s.record(s.db, a, it, "attached", "", nil, name)
	return &AttachmentDTO{ID: att.ID, Name: name, Size: n, Mime: mime, URL: s.SignedURL(att.ID), CreatedAt: att.CreatedAt}, nil
}

// DeleteAttachment removes an uploaded file (uploader or admin).
func (s *Service) DeleteAttachment(a *common.Actor, id uuid.UUID) error {
	var at Attachment
	if err := s.db.First(&at, "id = ?", id).Error; err != nil {
		return common.ErrNotFound("attachment not found")
	}
	var it Item
	if err := s.db.First(&it, "id = ? AND workspace_id = ?", at.ItemID, a.WorkspaceID).Error; err != nil {
		return common.ErrNotFound("attachment not found")
	}
	if _, err := s.projects.AuthorizeID(a, it.ProjectID, projects.PermComment); err != nil {
		return err
	}
	if (at.UploaderID == nil || *at.UploaderID != a.UserID) && !a.IsAdmin() {
		return common.ErrForbidden("you can only remove your own attachments")
	}
	if err := s.db.Delete(&at).Error; err != nil {
		return common.ErrInternal("could not remove attachment")
	}
	s.removeFile(at.Path)
	return nil
}

func (s *Service) removeFile(rel string) {
	if rel != "" {
		_ = os.Remove(filepath.Join(s.cfg.AttachmentsDir, rel))
	}
}

// OpenFile verifies a signed URL and returns the file's path, name and type.
func (s *Service) OpenFile(id uuid.UUID, expRaw, sig string) (path, name, mime string, err error) {
	exp, perr := strconv.ParseInt(expRaw, 10, 64)
	if perr != nil || time.Now().Unix() > exp || !hmac.Equal([]byte(sig), []byte(s.sign(id, exp))) {
		return "", "", "", common.ErrUnauthorized("this link has expired — reload the item")
	}
	var at Attachment
	if e := s.db.First(&at, "id = ?", id).Error; e != nil {
		return "", "", "", common.ErrNotFound("file not found")
	}
	return filepath.Join(s.cfg.AttachmentsDir, at.Path), at.Name, at.Mime, nil
}

// ServeFile is the handler body for GET /files/:id.
func (s *Service) ServeFile(w http.ResponseWriter, r *http.Request, id uuid.UUID) error {
	path, name, mime, err := s.OpenFile(id, r.URL.Query().Get("exp"), r.URL.Query().Get("sig"))
	if err != nil {
		return err
	}
	if mime != "" {
		w.Header().Set("Content-Type", mime)
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", name))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox")
	http.ServeFile(w, r, path)
	return nil
}
