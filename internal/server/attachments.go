package server

import (
	"bufio"
	"crypto/subtle"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/alexandrebouttierdev/supportaps/internal/security"
	"github.com/alexandrebouttierdev/supportaps/internal/tickets"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const maxAttachmentSize int64 = 10 << 20
const tenantAttachmentQuota int64 = 512 << 20

type attachment struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	ContentType string `json:"contentType"`
	Internal    bool   `json:"-"`
}

var attachmentTypes = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp"}

func (s *server) apiUpload(c *gin.Context)   { s.upload(c, scope(c), "", false) }
func (s *server) apiDownload(c *gin.Context) { s.download(c, scope(c)) }
func (s *server) staffDownload(c *gin.Context) {
	if scope, ok := s.staffScope(c); ok {
		s.download(c, scope)
	}
}

func attachmentForm(c *gin.Context) bool {
	return c.Request.Method == "POST" && strings.HasSuffix(c.FullPath(), "/attachments") && c.ContentType() == "multipart/form-data"
}

func (s *server) staffUpload(c *gin.Context) {
	if scope, ok := s.staffScope(c); ok {
		s.upload(c, scope, currentSession(c).CSRF, true)
	}
}

func (s *server) portalUpload(c *gin.Context) {
	s.upload(c, portalScope(c), c.MustGet("portal_session").(portalSession).CSRF, false)
}

func (s *server) portalDownload(c *gin.Context) { s.download(c, portalScope(c)) }

func smallPart(reader *multipart.Reader, name string) (string, error) {
	part, err := reader.NextPart()
	if err != nil || part.FormName() != name || part.FileName() != "" {
		return "", tickets.ErrInvalid
	}
	data, err := io.ReadAll(io.LimitReader(part, 129))
	if err != nil || len(data) > 128 {
		return "", tickets.ErrInvalid
	}
	return string(data), nil
}

func (s *server) upload(c *gin.Context, scope tickets.Scope, csrf string, staff bool) {
	select {
	case s.uploads <- struct{}{}:
		defer func() { <-s.uploads }()
	default:
		fail(c, 429, "Trop de téléversements simultanés.")
		return
	}
	if s.config.AttachmentsPath == "" {
		fail(c, 503, "Stockage des fichiers indisponible.")
		return
	}
	ticket, err := s.tickets.Get(c.Request.Context(), scope, c.Param("id"))
	if err != nil {
		result(c, err)
		return
	}
	multipart, err := c.Request.MultipartReader()
	if err != nil {
		fail(c, 400, "Formulaire multipart requis.")
		return
	}
	internal := false
	if csrf != "" {
		supplied, err := smallPart(multipart, "csrf")
		if err != nil || subtle.ConstantTimeCompare([]byte(supplied), []byte(csrf)) != 1 {
			fail(c, 403, "Formulaire expiré.")
			return
		}
	}
	if staff {
		visibility, err := smallPart(multipart, "visibility")
		if err != nil || (visibility != "public" && visibility != "internal") {
			result(c, tickets.ErrInvalid)
			return
		}
		internal = visibility == "internal" || ticket.Kind == "internal"
	}
	part, err := multipart.NextPart()
	if err != nil || part.FormName() != "file" {
		fail(c, 400, "Champ fichier requis.")
		return
	}
	name := part.FileName()
	if name == "" || len(name) > 200 || strings.ContainsAny(name, "/\\\r\n\x00") {
		fail(c, 400, "Nom de fichier invalide.")
		return
	}
	reader := bufio.NewReader(part)
	header, err := reader.Peek(512)
	if err != nil && !errors.Is(err, io.EOF) {
		fail(c, 400, "Lecture du fichier impossible.")
		return
	}
	format := http.DetectContentType(header)
	if attachmentTypes[strings.ToLower(filepath.Ext(name))] != format {
		fail(c, 415, "Format de fichier refusé.")
		return
	}
	root, err := os.OpenRoot(s.config.AttachmentsPath)
	if err != nil {
		result(c, err)
		return
	}
	defer root.Close()
	id := security.Token()
	file, err := root.OpenFile(id, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		result(c, err)
		return
	}
	committed := false
	defer func() {
		if !committed {
			_ = root.Remove(id)
		}
	}()
	size, copyErr := io.Copy(file, io.LimitReader(reader, maxAttachmentSize+1))
	var syncErr error
	if copyErr == nil && size > 0 && size <= maxAttachmentSize {
		syncErr = file.Sync()
	}
	closeErr := file.Close()
	if size > maxAttachmentSize {
		fail(c, 413, "Fichier trop volumineux.")
		return
	}
	if copyErr != nil || syncErr != nil || closeErr != nil || size == 0 {
		fail(c, 400, "Enregistrement du fichier impossible.")
		return
	}
	if _, err := multipart.NextPart(); !errors.Is(err, io.EOF) {
		fail(c, 400, "Un seul fichier est autorisé.")
		return
	}
	if err := syncAttachmentDirectory(root); err != nil {
		result(c, err)
		return
	}
	err = s.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var usage struct {
			Bytes int64
			Files int
		}
		if err := tx.Raw("SELECT COALESCE(SUM(a.size),0) AS bytes,COALESCE(SUM(CASE WHEN a.ticket_id=? THEN 1 ELSE 0 END),0) AS files FROM ticket_attachments a JOIN tickets t ON a.ticket_id=t.id WHERE t.application_id=?", ticket.ID, scope.ApplicationID).Scan(&usage).Error; err != nil {
			return err
		}
		if usage.Bytes+size > tenantAttachmentQuota || usage.Files >= 10 {
			return tickets.ErrConflict
		}
		return tx.Exec("INSERT INTO ticket_attachments(id,ticket_id,name,size,content_type,created_at,internal) VALUES(?,?,?,?,?,?,?)", id, ticket.ID, name, size, format, time.Now().Unix(), internal).Error
	})
	if err != nil {
		result(c, err)
		return
	}
	committed = true
	switch {
	case staff:
		c.Redirect(303, "/admin/tickets/"+ticket.ID+"?app="+strconv.FormatInt(scope.ApplicationID, 10))
	case csrf != "":
		c.Redirect(303, "/tickets/"+ticket.Number)
	default:
		c.JSON(201, attachment{ID: id, Name: name, Size: size, ContentType: format})
	}
}

func (s *server) download(c *gin.Context, scope tickets.Scope) {
	ticket, err := s.tickets.Get(c.Request.Context(), scope, c.Param("id"))
	if err != nil {
		result(c, err)
		return
	}
	var file attachment
	query := s.attachmentQuery(c, scope, ticket.ID)
	if err := query.Where("id=?", c.Param("attachment")).Take(&file).Error; err != nil {
		result(c, err)
		return
	}
	if filepath.Base(file.ID) != file.ID || len(file.ID) != 43 {
		fail(c, 404, "Fichier introuvable.")
		return
	}
	root, err := os.OpenRoot(s.config.AttachmentsPath)
	if err != nil {
		fail(c, 404, "Fichier introuvable.")
		return
	}
	defer root.Close()
	stream, err := root.Open(file.ID)
	if err != nil {
		fail(c, 404, "Fichier introuvable.")
		return
	}
	defer stream.Close()
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": file.Name}))
	c.DataFromReader(200, file.Size, "application/octet-stream", stream, nil)
}

func (s *server) listAttachments(c *gin.Context, scope tickets.Scope, ticketID string) ([]attachment, error) {
	var files []attachment
	err := s.attachmentQuery(c, scope, ticketID).Order("created_at,id").Limit(10).Find(&files).Error
	return files, err
}

func (s *server) attachmentQuery(c *gin.Context, scope tickets.Scope, ticketID string) *gorm.DB {
	db := s.db.WithContext(c.Request.Context()).Table("ticket_attachments").Where("ticket_id=?", ticketID)
	if !scope.Staff {
		db = db.Where("internal=0")
	}
	return db
}

func syncAttachmentDirectory(root *os.Root) error {
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
