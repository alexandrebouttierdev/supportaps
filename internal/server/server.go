// Package server relie les interfaces HTTP aux services métier.
package server

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/alexandrebouttierdev/supportaps/internal/notifications"
	"github.com/alexandrebouttierdev/supportaps/internal/security"
	"github.com/alexandrebouttierdev/supportaps/internal/tickets"
	"github.com/alexandrebouttierdev/supportaps/web"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Config struct {
	MetricsDigest   string
	Mailer          *notifications.Mailer
	Location        *time.Location
	Vault           *security.Vault
	AdminHost       string
	Secure          bool
	Version         string
	PortalEmail     bool
	AttachmentsPath string
	SealEmail       func(string) (string, error)
}

type server struct {
	measurements metrics
	apiLimit     keyLimiter
	db           *gorm.DB
	tickets      tickets.Service
	config       Config
	loginSlots   chan struct{}
	requests     chan struct{}
	uploads      chan struct{}
	exports      chan struct{}
	loginUntil   atomic.Int64
}

func New(db *gorm.DB, config Config) (*gin.Engine, error) {
	if config.Location == nil {
		config.Location = time.UTC
	}
	templates, err := web.Templates()
	if err != nil {
		return nil, err
	}
	s := server{measurements: metrics{started: time.Now()}, db: db, tickets: tickets.Service{DB: db, SealEmail: config.SealEmail, AdminHost: config.AdminHost}, config: config, loginSlots: make(chan struct{}, 1), requests: make(chan struct{}, 32), uploads: make(chan struct{}, 4), exports: make(chan struct{}, 2)}
	r := gin.New()
	if err := r.SetTrustedProxies(nil); err != nil {
		return nil, err
	}
	r.SetHTMLTemplate(templates)
	r.Use(s.capacity, s.headers, func(c *gin.Context) {
		defer func() {
			if recover() != nil {
				fail(c, 500, "Erreur interne.")
			}
		}()
		c.Next()
	})
	r.GET("/health", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	r.GET("/ready", func(c *gin.Context) {
		var ready int
		if err := db.WithContext(c.Request.Context()).Raw("SELECT 1").Scan(&ready).Error; err != nil || ready != 1 {
			fail(c, 503, "Service indisponible.")
			return
		}
		c.JSON(200, gin.H{"status": "ok"})
	})
	if config.MetricsDigest != "" {
		r.GET("/metrics", s.metricsSnapshot)
	}
	r.GET("/version", func(c *gin.Context) { c.JSON(200, gin.H{"version": config.Version}) })
	r.GET("/", s.home)
	s.portalRoutes(r)
	r.GET("/assets/:name", s.asset)
	r.GET("/admin/login", s.loginForm)
	r.POST("/admin/login", s.login)
	admin := r.Group("/admin", s.session)
	admin.GET("", s.dashboard)
	admin.GET("/applications", requireAppManager, s.dashboard)
	admin.GET("/administrators", requireSuper, s.accounts)
	admin.POST("/administrators/:id/applications", requireSuper, s.setAccountAccess)
	admin.POST("/administrators/:id/sessions/revoke", requireSuper, s.revokeAccountSessions)
	admin.POST("/sessions/revoke-others", s.revokeOtherSessions)
	admin.GET("/account", s.accountPage)
	admin.POST("/account/password", s.accountPassword)
	admin.GET("/kanban", s.kanban)
	admin.POST("/kanban/:id/status", requireTicketWrite, s.kanbanMove)
	admin.POST("/logout", s.logout)
	admin.POST("/applications", requireAppManager, s.newApplication)
	admin.GET("/applications/:application/settings", requireAppManager, s.applicationSettings)
	admin.POST("/applications/:application/settings", requireAppManager, s.saveApplicationSettings)
	admin.POST("/applications/:application/branding", requireAppManager, s.saveBranding)
	admin.POST("/applications/:application/taxonomy", requireAppManager, s.saveTaxonomy)
	admin.POST("/applications/:application/responses", requireAppManager, s.saveResponse)
	admin.POST("/applications/:application/smtp", requireAppManager, s.saveSMTP)
	admin.POST("/applications/:application/key", requireAppManager, s.newKey)
	admin.POST("/applications/:application/domain", requireAppManager, s.addDomain)
	admin.POST("/applications/:application/active", requireAppManager, s.setApplicationActive)
	admin.POST("/keys/:key/revoke", requireAppManager, s.revokeKey)
	admin.GET("/tickets/new", requireTicketWrite, s.newTicketForm)
	admin.POST("/tickets", requireTicketWrite, s.newTicket)
	admin.POST("/tickets/batch", requireTicketWrite, s.batchTickets)
	admin.GET("/tickets/:id/edit", requireTicketWrite, s.editTicket)
	admin.GET("/tickets/:id", s.staffTicket)
	admin.POST("/tickets/:id/reply", requireTicketWrite, s.staffReply)
	admin.POST("/tickets/:id/status", requireTicketWrite, s.staffStatus)
	admin.POST("/tickets/:id/workflow", requireTicketWrite, s.ticketWorkflow)
	admin.GET("/reminders", s.reminders)
	admin.GET("/privacy", requireAppManager, s.adminPrivacy)
	admin.GET("/notifications", requireAppManager, s.notifications)
	admin.POST("/notifications/test", requireAppManager, s.testNotification)
	admin.POST("/notifications/:id/retry", requireAppManager, s.retryNotification)
	admin.POST("/privacy/erase", requireAppManager, s.erasePrivacy)
	admin.GET("/tickets/:id/attachments/:attachment", s.staffDownload)
	admin.POST("/tickets/:id/attachments", requireTicketWrite, s.staffUpload)
	api := r.Group("/api/v1", s.apiKey)
	api.GET("/tickets", s.list)
	api.POST("/tickets", s.create)
	api.GET("/tickets/:id", s.get)
	api.GET("/tickets/:id/status", s.status)
	api.POST("/tickets/:id/reply-token", s.issueReplyToken)
	api.GET("/tickets/:id/messages", s.messages)
	api.POST("/tickets/:id/messages", s.reply)
	api.POST("/tickets/:id/reopen", s.reopen)
	api.POST("/tickets/:id/attachments", s.apiUpload)
	api.GET("/tickets/:id/attachments/:attachment", s.apiDownload)
	r.NoRoute(func(c *gin.Context) { fail(c, 404, "Page introuvable.") })
	return r, nil
}

func (s *server) headers(c *gin.Context) {
	start := time.Now()
	id := security.Token()
	c.Header("X-Request-ID", id)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("X-Frame-Options", "DENY")
	c.Header("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	c.Header("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self'; connect-src 'self'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
	c.Header("Cache-Control", "no-store")
	c.Header("Cross-Origin-Embedder-Policy", "require-corp")
	c.Header("Cross-Origin-Opener-Policy", "same-origin")
	c.Header("Cross-Origin-Resource-Policy", "same-origin")
	if s.config.Secure {
		c.Header("Strict-Transport-Security", "max-age=31536000")
	}
	host := security.Host(c.Request.Host)
	if host == "" {
		fail(c, 400, "Domaine invalide.")
		return
	}
	c.Set("host", host)
	limit := int64(65536)
	if c.Request.Method == "POST" && c.FullPath() == "/admin/applications/:application/branding" {
		limit = 384 << 10
	}
	if c.Request.Method == "POST" && strings.HasSuffix(c.FullPath(), "/attachments") {
		limit = maxAttachmentSize + 65536
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
	c.Next()
	s.measurements.requests.Add(1)
	if c.Writer.Status() >= 500 {
		s.measurements.failures.Add(1)
	}
	elapsed := time.Since(start)
	if elapsed >= 0 {
		s.measurements.secondsMicro.Add(elapsed.Microseconds())
	}
	slog.Info("requête HTTP", "id", id, "method", c.Request.Method, "route", c.FullPath(), "status", c.Writer.Status(), "duration_ms", elapsed.Milliseconds())
}

// withShell ajoute la navigation des écrans authentifiés sans changer les données de la page.
func withShell(c *gin.Context, data gin.H) gin.H {
	if data == nil {
		data = gin.H{}
	}
	raw, ok := c.Get("session")
	if !ok {
		return data
	}
	current := raw.(session)
	if _, exists := data["CSRF"]; !exists {
		data["CSRF"] = current.CSRF
	}
	data["Nav"] = gin.H{
		"CanManage": current.manageApplications(),
		"CanGrant":  current.Role == "super",
		"CanWrite":  current.writeTickets(),
	}
	data["Path"] = c.Request.URL.Path
	data["TicketSection"] = c.Request.URL.Path == "/admin" || strings.HasPrefix(c.Request.URL.Path, "/admin/tickets/")
	data["ApplicationSection"] = strings.HasPrefix(c.Request.URL.Path, "/admin/applications")
	return data
}

func fail(c *gin.Context, status int, message string) {
	id := c.Writer.Header().Get("X-Request-ID")
	if !strings.HasPrefix(c.Request.URL.Path, "/api/") && strings.Contains(c.GetHeader("Accept"), "text/html") {
		c.Abort()
		c.HTML(status, "error", withShell(c, gin.H{"Message": message, "RequestID": id}))
		return
	}
	c.AbortWithStatusJSON(status, gin.H{"error": gin.H{"message": message, "requestId": id}})
}

func result(c *gin.Context, err error) {
	switch {
	case errors.Is(err, tickets.ErrInvalid):
		fail(c, 400, "Données invalides.")
	case errors.Is(err, tickets.ErrConflict):
		fail(c, 409, "L’opération est incompatible avec l’état actuel.")
	case errors.Is(err, gorm.ErrRecordNotFound):
		fail(c, 404, "Ressource introuvable.")
	default:
		fail(c, 500, "Erreur interne.")
	}
}

func decode(c *gin.Context, value any) bool {
	if c.ContentType() != "application/json" {
		fail(c, 415, "Format JSON requis.")
		return false
	}
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			fail(c, 413, "Requête trop volumineuse.")
			return false
		}
		fail(c, 400, "Données JSON invalides.")
		return false
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		fail(c, 400, "Données JSON invalides.")
		return false
	}
	return true
}

type application struct {
	ID                       int64
	Name, Slug, Prefix, Host string
	Active                   bool
}

func (s *server) home(c *gin.Context) {
	host := c.GetString("host")
	if host == s.config.AdminHost {
		c.Redirect(303, "/admin")
		return
	}
	var app application
	err := s.db.WithContext(c.Request.Context()).Table("applications AS a").Select("a.*").Joins("JOIN application_domains d ON d.application_id=a.id").Where("d.host=? AND a.active=1", host).Take(&app).Error
	if err != nil {
		result(c, err)
		return
	}
	var settings branding
	err = s.db.WithContext(c.Request.Context()).Table("application_settings").Select("description,logo_type,favicon_type").Where("application_id=?", app.ID).Take(&settings).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		result(c, err)
		return
	}
	c.HTML(200, "home", gin.H{"Name": app.Name, "EmailEnabled": s.config.PortalEmail, "Brand": settings})
}

func (s *server) asset(c *gin.Context) {
	path := c.Param("name")
	switch path {
	case "app.css", "premium.css", "htmx.min.js", "kanban.js", "ticket.js", "theme.js", "favicon.svg", "public-sans.woff2":
	default:
		fail(c, 404, "Ressource introuvable.")
		return
	}
	data, err := web.Asset(path)
	if err != nil {
		fail(c, 404, "Ressource introuvable.")
		return
	}
	mime := "text/javascript; charset=utf-8"
	switch path {
	case "app.css", "premium.css":
		mime = "text/css; charset=utf-8"
	case "favicon.svg":
		mime = "image/svg+xml"
	case "public-sans.woff2":
		mime = "font/woff2"
	}
	c.Data(200, mime, data)
}

type key struct {
	ID, ApplicationID int64
	Permissions       string
}

func (s *server) apiKey(c *gin.Context) {
	if c.GetString("host") != s.config.AdminHost {
		fail(c, 404, "Ressource introuvable.")
		return
	}
	raw, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !ok || len(raw) != 43 {
		fail(c, 401, "Authentification requise.")
		return
	}
	var k key
	now := time.Now().Unix()
	db := s.db.WithContext(c.Request.Context())
	err := db.Table("api_keys k").Select("k.id,k.application_id,k.permissions").
		Joins("JOIN applications a ON a.id=k.application_id AND a.active=1").
		Where("k.digest=? AND k.revoked_at IS NULL AND (k.expires_at IS NULL OR k.expires_at>?)", security.Digest(raw), now).Take(&k).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			fail(c, 401, "Authentification requise.")
		} else {
			result(c, err)
		}
		return
	}
	if !s.apiLimit.allow(k.ID, time.Now()) {
		c.Header("Retry-After", "60")
		fail(c, 429, "Trop de requêtes pour cette clé.")
		return
	}
	if c.Request.Method == "POST" && k.Permissions != "read,write" {
		fail(c, 403, "Permission insuffisante.")
		return
	}
	if err := db.Exec("UPDATE api_keys SET last_used_at=? WHERE id=? AND (last_used_at IS NULL OR last_used_at<?)", now, k.ID, now-300).Error; err != nil {
		result(c, err)
		return
	}
	c.Set("key", k)
	c.Next()
}

func scope(c *gin.Context) tickets.Scope {
	return tickets.Scope{ApplicationID: c.MustGet("key").(key).ApplicationID}
}

func page(c *gin.Context) int {
	value, _ := strconv.Atoi(c.Query("page"))
	return min(max(0, value), 10000)
}

func (s *server) list(c *gin.Context) {
	list, err := s.tickets.List(c.Request.Context(), scope(c), c.Query("status"), page(c))
	if err != nil {
		result(c, err)
		return
	}
	c.JSON(200, gin.H{"items": list, "page": page(c), "pageSize": 50})
}

func (s *server) create(c *gin.Context) {
	var input tickets.Input
	if !decode(c, &input) {
		return
	}
	k := c.MustGet("key").(key)
	var app application
	if err := s.db.WithContext(c.Request.Context()).Table("application_domains").Select("host").Where("application_id=? AND is_primary=1", k.ApplicationID).Take(&app).Error; err != nil {
		result(c, err)
		return
	}
	ticket, reused, err := s.tickets.Create(c.Request.Context(), scope(c), input, "customer", "api", k.ID, c.GetHeader("Idempotency-Key"))
	if err != nil {
		result(c, err)
		return
	}
	code := 201
	if reused {
		code = 200
	}
	c.JSON(code, gin.H{"id": ticket.ID, "ticketNumber": ticket.Number, "status": ticket.Status, "url": "https://" + app.Host + "/tickets/" + ticket.Number, "createdAt": time.Unix(ticket.CreatedAt, 0).UTC(), "replyToken": security.TicketToken(apiSecret(c), "api", ticket.ID)})
}

func (s *server) get(c *gin.Context) {
	ticket, err := s.tickets.Get(c.Request.Context(), scope(c), c.Param("id"))
	if err != nil {
		result(c, err)
		return
	}
	c.JSON(200, ticket)
}

func (s *server) status(c *gin.Context) {
	ticket, err := s.tickets.Get(c.Request.Context(), scope(c), c.Param("id"))
	if err != nil {
		result(c, err)
		return
	}
	c.JSON(200, gin.H{"status": ticket.Status})
}

func (s *server) messages(c *gin.Context) {
	messages, err := s.tickets.Messages(c.Request.Context(), scope(c), c.Param("id"), page(c))
	if err != nil {
		result(c, err)
		return
	}
	c.JSON(200, gin.H{"items": messages, "page": page(c), "pageSize": 50})
}

func apiSecret(c *gin.Context) string {
	return strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
}

func (s *server) reply(c *gin.Context) {
	var input struct {
		Message string `json:"message"`
	}
	if !decode(c, &input) {
		return
	}
	ticket, err := s.tickets.Get(c.Request.Context(), scope(c), c.Param("id"))
	if err != nil {
		result(c, err)
		return
	}
	if !security.VerifyTicketToken(apiSecret(c), "api", ticket.ID, c.GetHeader("X-Ticket-Token")) {
		fail(c, 403, "Jeton de réponse invalide.")
		return
	}
	if err := s.tickets.Reply(c.Request.Context(), scope(c), ticket.ID, input.Message, false); err != nil {
		result(c, err)
		return
	}
	c.Status(201)
}

func (s *server) reopen(c *gin.Context) {
	if err := s.tickets.Transition(c.Request.Context(), scope(c), c.Param("id"), "REOPENED"); err != nil {
		result(c, err)
		return
	}
	c.Status(204)
}

// issueReplyToken permet au backend de récupérer une autorisation après rotation de sa clé.
func (s *server) issueReplyToken(c *gin.Context) {
	ticket, err := s.tickets.Get(c.Request.Context(), scope(c), c.Param("id"))
	if err != nil {
		result(c, err)
		return
	}
	c.JSON(200, gin.H{"replyToken": security.TicketToken(apiSecret(c), "api", ticket.ID)})
}

func (s *server) capacity(c *gin.Context) {
	select {
	case s.requests <- struct{}{}:
		defer func() { <-s.requests }()
		c.Next()
	default:
		fail(c, 503, "Service momentanément saturé.")
	}
}
