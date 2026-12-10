package server

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/alexandrebouttierdev/supportaps/internal/security"
	"github.com/alexandrebouttierdev/supportaps/internal/tickets"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type portalSession struct {
	CustomerID  int64
	CSRF, Email string
}

func (s *server) portalRoutes(r *gin.Engine) {
	public := r.Group("", s.portalApplication)
	public.GET("/branding/:name", s.portalBranding)
	public.GET("/login", s.portalLoginForm)
	public.POST("/login", s.portalLogin)
	public.GET("/confirm", s.portalConfirmForm)
	public.POST("/confirm", s.portalConfirm)
	private := public.Group("", s.portalSession)
	private.GET("/tickets", s.portalList)
	private.POST("/tickets", s.portalCreate)
	private.GET("/tickets/:id", s.portalTicket)
	private.POST("/tickets/:id/reply", s.portalReply)
	private.POST("/tickets/:id/attachments", s.portalUpload)
	private.GET("/tickets/:id/attachments/:attachment", s.portalDownload)
	private.POST("/tickets/:id/reopen", s.portalReopen)
	private.POST("/logout", s.portalLogout)
	private.GET("/privacy", s.portalPrivacy)
	private.POST("/privacy/request", s.requestPrivacy)
	private.POST("/privacy/export", s.exportPrivacy)
}

func (s *server) portalApplication(c *gin.Context) {
	var app application
	err := s.db.WithContext(c.Request.Context()).Table("applications a").Select("a.*,d.host").
		Joins("JOIN application_domains d ON d.application_id=a.id").Where("d.host=? AND a.active=1", c.GetString("host")).Take(&app).Error
	if err != nil {
		result(c, err)
		return
	}
	c.Set("application", app)
	c.Next()
}

func (s *server) portalChallenge(c *gin.Context) string {
	challenge := security.Token()
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie("supportops_portal_form", challenge, 600, "/", "", s.config.Secure, true)
	return challenge
}

func checkPortalChallenge(c *gin.Context) bool {
	challenge, _ := c.Cookie("supportops_portal_form")
	if len(challenge) != 43 || subtle.ConstantTimeCompare([]byte(challenge), []byte(c.PostForm("csrf"))) != 1 {
		fail(c, 403, "Formulaire expiré.")
		return false
	}
	return true
}

func (s *server) portalLoginForm(c *gin.Context) {
	if !s.config.PortalEmail {
		fail(c, 503, "Connexion par email indisponible.")
		return
	}
	c.HTML(200, "portal_login", gin.H{"CSRF": s.portalChallenge(c)})
}

func (s *server) portalLogin(c *gin.Context) {
	if !s.config.PortalEmail {
		fail(c, 503, "Connexion par email indisponible.")
		return
	}
	if !checkPortalChallenge(c) {
		return
	}
	app := c.MustGet("application").(application)
	email := strings.ToLower(strings.TrimSpace(c.PostForm("email")))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 254 {
		result(c, tickets.ErrInvalid)
		return
	}
	now := time.Now().Unix()
	db := s.db.WithContext(c.Request.Context())
	allowed, err := consumeAuthLimit(db, "portal", strconv.FormatInt(app.ID, 10), now, 3600, 120)
	if err != nil {
		result(c, err)
		return
	}
	if !allowed {
		c.Header("Retry-After", "3600")
		fail(c, 429, "Trop de demandes, réessayez plus tard.")
		return
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("email_outbox").Where("state='pending'").Count(&count).Error; err != nil {
			return err
		}
		if count >= 1000 {
			return nil
		}
		limit := tx.Exec("INSERT INTO portal_login_limits VALUES(?,?,?) ON CONFLICT(application_id,email) DO UPDATE SET next_allowed=excluded.next_allowed WHERE next_allowed<=?", app.ID, email, now+120, now)
		if limit.Error != nil || limit.RowsAffected == 0 {
			return limit.Error
		}
		token := security.Token()
		if err := tx.Exec("INSERT INTO magic_link_tokens VALUES(?,?,?,?,?)", security.Digest(token), app.ID, app.Host, email, now+900).Error; err != nil {
			return err
		}
		// Le lien de la file est chiffré par la configuration SMTP avant sa persistance.
		body := "Bonjour,\n\nConfirmez votre connexion au support dans les 15 minutes :\nhttps://" + app.Host + "/confirm?token=" + token + "\n"
		encrypted, err := s.config.SealEmail(body)
		if err != nil {
			return err
		}
		return tx.Exec("INSERT INTO email_outbox(id,recipient,subject,body,next_attempt,application_id,purpose,expires_at) VALUES(?,?,?,?,?,?,'login',?)", security.Token(), email, "Connexion au support", encrypted, now, app.ID, now+900).Error
	})
	if err != nil {
		result(c, err)
		return
	}
	c.HTML(202, "portal_sent", nil)
}

func (s *server) portalConfirmForm(c *gin.Context) {
	token := c.Query("token")
	if len(token) != 43 {
		fail(c, 400, "Lien invalide.")
		return
	}
	c.HTML(200, "portal_confirm", gin.H{"Token": token, "CSRF": s.portalChallenge(c)})
}

func (s *server) portalConfirm(c *gin.Context) {
	if !checkPortalChallenge(c) {
		return
	}
	raw := c.PostForm("token")
	if len(raw) != 43 {
		fail(c, 400, "Lien invalide.")
		return
	}
	app := c.MustGet("application").(application)
	now := time.Now().Unix()
	sessionToken, csrf := security.Token(), security.Token()
	err := s.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var token struct{ Email string }
		if err := tx.Table("magic_link_tokens").Where("digest=? AND application_id=? AND host=? AND expires_at>?", security.Digest(raw), app.ID, app.Host, now).Take(&token).Error; err != nil {
			return err
		}
		if err := tx.Exec("DELETE FROM magic_link_tokens WHERE digest=?", security.Digest(raw)).Error; err != nil {
			return err
		}
		if err := tx.Exec("INSERT INTO customers(application_id,email,name) VALUES(?,?,'') ON CONFLICT(application_id,email) DO NOTHING", app.ID, token.Email).Error; err != nil {
			return err
		}
		var customer struct{ ID int64 }
		if err := tx.Table("customers").Where("application_id=? AND email=?", app.ID, token.Email).Take(&customer).Error; err != nil {
			return err
		}
		previous, _ := c.Cookie("supportops_portal")
		if err := tx.Exec("DELETE FROM portal_sessions WHERE digest=? AND application_id=? AND host=?", security.Digest(previous), app.ID, app.Host).Error; err != nil {
			return err
		}
		return tx.Exec("INSERT INTO portal_sessions VALUES(?,?,?,?,?,?)", security.Digest(sessionToken), app.ID, customer.ID, app.Host, csrf, now+43200).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		fail(c, 400, "Lien expiré ou déjà utilisé.")
		return
	}
	if err != nil {
		result(c, err)
		return
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie("supportops_portal", sessionToken, 43200, "/", "", s.config.Secure, true)
	c.SetCookie("supportops_portal_form", "", -1, "/", "", s.config.Secure, true)
	c.Redirect(303, "/tickets")
}

func (s *server) portalSession(c *gin.Context) {
	app := c.MustGet("application").(application)
	raw, _ := c.Cookie("supportops_portal")
	var session portalSession
	err := s.db.WithContext(c.Request.Context()).Table("portal_sessions s").Select("s.customer_id,s.csrf,c.email").
		Joins("JOIN customers c ON c.application_id=s.application_id AND c.id=s.customer_id").
		Where("s.digest=? AND s.application_id=? AND s.host=? AND s.expires_at>?", security.Digest(raw), app.ID, app.Host, time.Now().Unix()).Take(&session).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.Redirect(303, "/login")
		c.Abort()
		return
	}
	if err != nil {
		result(c, err)
		return
	}
	if c.Request.Method == "POST" && !attachmentForm(c) && subtle.ConstantTimeCompare([]byte(session.CSRF), []byte(c.PostForm("csrf"))) != 1 {
		fail(c, 403, "Formulaire expiré.")
		return
	}
	c.Set("portal_session", session)
	c.Next()
}

func portalScope(c *gin.Context) tickets.Scope {
	return tickets.Scope{ApplicationID: c.MustGet("application").(application).ID, CustomerID: c.MustGet("portal_session").(portalSession).CustomerID}
}

func (s *server) portalList(c *gin.Context) {
	items, err := s.tickets.List(c.Request.Context(), portalScope(c), "", page(c))
	if err != nil {
		result(c, err)
		return
	}
	c.HTML(200, "portal_list", gin.H{"Items": items, "CSRF": c.MustGet("portal_session").(portalSession).CSRF, "Next": page(c) + 1})
}

func (s *server) portalCreate(c *gin.Context) {
	session := c.MustGet("portal_session").(portalSession)
	input := tickets.Input{Email: session.Email, Subject: c.PostForm("subject"), Message: c.PostForm("message")}
	ticket, _, err := s.tickets.Create(c.Request.Context(), portalScope(c), input, "customer", "portal", 0, "")
	if err != nil {
		result(c, err)
		return
	}
	c.Redirect(303, "/tickets/"+ticket.Number)
}

func (s *server) portalTicket(c *gin.Context) {
	scope := portalScope(c)
	ticket, err := s.tickets.Get(c.Request.Context(), scope, c.Param("id"))
	if err != nil {
		result(c, err)
		return
	}
	messages, err := s.tickets.Messages(c.Request.Context(), scope, ticket.ID, page(c))
	if err != nil {
		result(c, err)
		return
	}
	files, err := s.listAttachments(c, portalScope(c), ticket.ID)
	if err != nil {
		result(c, err)
		return
	}
	c.HTML(200, "portal_ticket", gin.H{"Files": files, "Ticket": ticket, "Messages": messages, "CSRF": c.MustGet("portal_session").(portalSession).CSRF, "ReplyToken": security.TicketToken(c.MustGet("portal_session").(portalSession).CSRF, "portal", ticket.ID)})
}

func (s *server) portalReply(c *gin.Context) {
	scope := portalScope(c)
	ticket, err := s.tickets.Get(c.Request.Context(), scope, c.Param("id"))
	if err != nil {
		result(c, err)
		return
	}
	session := c.MustGet("portal_session").(portalSession)
	if !security.VerifyTicketToken(session.CSRF, "portal", ticket.ID, c.PostForm("reply_token")) {
		fail(c, 403, "Jeton de réponse invalide.")
		return
	}
	if err := s.tickets.Reply(c.Request.Context(), scope, ticket.ID, c.PostForm("message"), false); err != nil {
		result(c, err)
		return
	}
	c.Redirect(303, "/tickets/"+ticket.Number)
}

func (s *server) portalReopen(c *gin.Context) {
	if err := s.tickets.Transition(c.Request.Context(), portalScope(c), c.Param("id"), "REOPENED"); err != nil {
		result(c, err)
		return
	}
	c.Redirect(303, "/tickets/"+c.Param("id"))
}

func (s *server) portalLogout(c *gin.Context) {
	raw, _ := c.Cookie("supportops_portal")
	app := c.MustGet("application").(application)
	if err := s.db.WithContext(c.Request.Context()).Exec("DELETE FROM portal_sessions WHERE digest=? AND application_id=? AND host=?", security.Digest(raw), app.ID, app.Host).Error; err != nil {
		result(c, err)
		return
	}
	c.SetCookie("supportops_portal", "", -1, "/", "", s.config.Secure, true)
	c.Redirect(303, "/")
}
