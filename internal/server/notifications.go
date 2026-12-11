package server

import (
	"errors"
	"github.com/alexandrebouttierdev/supportaps/internal/notifications"
	"github.com/alexandrebouttierdev/supportaps/internal/security"
	"github.com/alexandrebouttierdev/supportaps/internal/tickets"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"strconv"
)

type mailStatus struct {
	ID, Subject, State, Purpose string
	Attempts                    int
	CanRetry                    bool
}

func (s *server) notifications(c *gin.Context) {
	var rows []mailStatus
	db := s.db.WithContext(c.Request.Context())
	err := db.Table("email_outbox").Select("id,subject,state,purpose,attempts,(state='failed' AND length(body)>0 AND purpose<>'login') AS can_retry").
		Order("next_attempt DESC,id").Limit(50).Offset(page(c) * 50).Find(&rows).Error
	if err != nil {
		result(c, err)
		return
	}
	c.HTML(200, "notifications", withShell(c, gin.H{"Rows": rows, "CSRF": currentSession(c).CSRF, "Configured": s.config.SealEmail != nil, "Next": page(c) + 1}))
}

func (s *server) testNotification(c *gin.Context) {
	if s.config.SealEmail == nil {
		fail(c, 503, "SMTP indisponible.")
		return
	}
	current := currentSession(c)
	db := s.db.WithContext(c.Request.Context())
	var account administrator
	if err := db.Table("administrators").Where("id=?", current.AdministratorID).Take(&account).Error; err != nil {
		result(c, err)
		return
	}
	body, err := s.config.SealEmail("Ce message vérifie l’envoi SMTP de SupportOps.\n")
	if err != nil {
		result(c, err)
		return
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("email_outbox").Where("recipient=? AND purpose='test' AND next_attempt>unixepoch()-60", account.Email).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return tickets.ErrConflict
		}
		id := security.Token()
		if err := tx.Exec("INSERT INTO email_outbox(id,recipient,subject,body,next_attempt,purpose) VALUES(?,?,?,?,unixepoch(),'test')", id, account.Email, "Vérification SMTP SupportOps", body).Error; err != nil {
			return err
		}
		return auditAdmin(tx, c, "notifications.test", id)
	})
	if err != nil {
		result(c, err)
		return
	}
	c.Redirect(303, "/admin/notifications")
}

func (s *server) retryNotification(c *gin.Context) {
	if s.config.SealEmail == nil {
		fail(c, 503, "SMTP indisponible.")
		return
	}
	id := c.Param("id")
	err := s.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		op := tx.Exec("UPDATE email_outbox SET state='pending',attempts=0,next_attempt=unixepoch() WHERE id=? AND state='failed' AND length(body)>0 AND purpose<>'login'", id)
		if op.Error != nil {
			return op.Error
		}
		if op.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return auditAdmin(tx, c, "notifications.retry", id)
	})
	if err != nil {
		result(c, err)
		return
	}
	c.Redirect(303, "/admin/notifications")
}

func (s *server) saveSMTP(c *gin.Context) {
	if s.config.Mailer == nil {
		fail(c, 503, "SMTP indisponible.")
		return
	}
	id, _ := strconv.ParseInt(c.Param("application"), 10, 64)
	action := c.PostForm("action")
	err := s.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var app application
		if err := tx.Table("applications").Where("id=?", id).Take(&app).Error; err != nil {
			return err
		}
		switch action {
		case "save":
			configuration := notifications.Override{Address: c.PostForm("address"), Mode: c.PostForm("mode"), From: c.PostForm("from"),
				Name: c.PostForm("name"), ReplyTo: c.PostForm("reply_to"), Username: c.PostForm("username"), Password: c.PostForm("password")}
			if err := s.config.Mailer.SaveOverride(c.Request.Context(), tx, id, configuration); err != nil {
				return err
			}
		case "reset":
			if err := tx.Exec("DELETE FROM application_smtp WHERE application_id=?", id).Error; err != nil {
				return err
			}
		case "test":
			var account administrator
			if err := tx.Table("administrators").Where("id=?", currentSession(c).AdministratorID).Take(&account).Error; err != nil {
				return err
			}
			var count int64
			if err := tx.Table("email_outbox").Where("recipient=? AND application_id=? AND purpose='test' AND next_attempt>unixepoch()-60", account.Email, id).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return tickets.ErrConflict
			}
			body, err := s.config.SealEmail("Ce message vérifie l’envoi SMTP du portail.\n")
			if err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO email_outbox(id,recipient,subject,body,next_attempt,application_id,purpose) VALUES(?,?,?,?,unixepoch(),?,'test')", security.Token(), account.Email, "Vérification SMTP du portail", body, id).Error; err != nil {
				return err
			}
		default:
			return tickets.ErrInvalid
		}
		return auditAdmin(tx, c, "application.smtp."+action, strconv.FormatInt(id, 10))
	})
	if errors.Is(err, notifications.ErrInvalidOverride) {
		fail(c, 400, "Configuration SMTP non autorisée ou invalide.")
		return
	}
	if err != nil {
		result(c, err)
		return
	}
	if action == "test" {
		c.Redirect(303, "/admin/notifications")
		return
	}
	c.Redirect(303, "/admin/applications/"+strconv.FormatInt(id, 10)+"/settings")
}
