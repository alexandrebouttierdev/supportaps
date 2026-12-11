package server

import (
	"strconv"

	"github.com/alexandrebouttierdev/supportaps/internal/security"
	"github.com/alexandrebouttierdev/supportaps/internal/tickets"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func currentSession(c *gin.Context) session { return c.MustGet("session").(session) }

func (s session) manageApplications() bool { return s.Role == "super" || s.Role == "admin" }
func (s session) writeTickets() bool       { return s.manageApplications() || s.Role == "agent" }

func requireAppManager(c *gin.Context) {
	if !currentSession(c).manageApplications() {
		fail(c, 403, "Permission insuffisante.")
	}
}

func requireTicketWrite(c *gin.Context) {
	if !currentSession(c).writeTickets() {
		fail(c, 403, "Permission insuffisante.")
	}
}

func requireSuper(c *gin.Context) {
	if currentSession(c).Role != "super" {
		fail(c, 403, "Permission insuffisante.")
	}
}

func applicationAccess(db *gorm.DB, id int64) *gorm.DB {
	return db.Table("administrator_applications").Select("application_id").Where("administrator_id=?", id)
}

func (s *server) staffScope(c *gin.Context) (tickets.Scope, bool) {
	requested := c.Query("app")
	if requested == "" && !attachmentForm(c) {
		requested = c.PostForm("app")
	}
	id, err := strconv.ParseInt(requested, 10, 64)
	if err != nil || id <= 0 {
		result(c, tickets.ErrInvalid)
		return tickets.Scope{}, false
	}
	current := currentSession(c)
	if !current.manageApplications() {
		var count int64
		db := s.db.WithContext(c.Request.Context())
		if err := db.Table("administrator_applications").Where("administrator_id=? AND application_id=?", current.AdministratorID, id).Count(&count).Error; err != nil {
			result(c, err)
			return tickets.Scope{}, false
		}
		if count == 0 {
			fail(c, 404, "Ressource introuvable.")
			return tickets.Scope{}, false
		}
	}
	return tickets.Scope{ApplicationID: id, Staff: true, ActorID: current.AdministratorID}, true
}

type accountEntry struct {
	ID          int64
	Email, Role string
	Sessions    int64
}

func (s *server) accounts(c *gin.Context) {
	db := s.db.WithContext(c.Request.Context())
	var accounts []accountEntry
	if err := db.Raw(`SELECT a.id,a.email,a.role,(SELECT count(*) FROM sessions
  WHERE administrator_id=a.id AND expires_at>unixepoch()) AS sessions
  FROM administrators a ORDER BY a.id LIMIT 50 OFFSET ?`, page(c)*50).Scan(&accounts).Error; err != nil {
		result(c, err)
		return
	}
	var apps []application
	if err := db.Table("applications").Order("name,id").Limit(100).Find(&apps).Error; err != nil {
		result(c, err)
		return
	}
	var access []struct {
		AdministratorID, ApplicationID int64
		Name                           string
	}
	if len(accounts) > 0 {
		ids := make([]int64, 0, len(accounts))
		for _, account := range accounts {
			ids = append(ids, account.ID)
		}
		err := db.Raw(`SELECT m.administrator_id,m.application_id,a.name FROM administrator_applications m
   JOIN applications a ON a.id=m.application_id WHERE m.administrator_id IN (?) ORDER BY a.name LIMIT 500`, ids).Scan(&access).Error
		if err != nil {
			result(c, err)
			return
		}
	}
	assigned := make(map[int64][]string)
	for _, grant := range access {
		assigned[grant.AdministratorID] = append(assigned[grant.AdministratorID], grant.Name)
	}
	c.HTML(200, "accounts", withShell(c, gin.H{"Accounts": accounts, "Apps": apps, "Assigned": assigned, "CSRF": currentSession(c).CSRF, "Next": page(c) + 1}))
}

func (s *server) setAccountAccess(c *gin.Context) {
	id, idErr := strconv.ParseInt(c.Param("id"), 10, 64)
	app, appErr := strconv.ParseInt(c.PostForm("app"), 10, 64)
	action := c.PostForm("action")
	if idErr != nil || appErr != nil || id <= 0 || app <= 0 || (action != "grant" && action != "revoke") {
		result(c, tickets.ErrInvalid)
		return
	}
	err := s.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var account struct{ ID int64 }
		if err := tx.Table("administrators").Where("id=? AND role IN ('agent','reader')", id).Take(&account).Error; err != nil {
			return err
		}
		var applicationRow struct{ ID int64 }
		if err := tx.Table("applications").Where("id=?", app).Take(&applicationRow).Error; err != nil {
			return err
		}
		var change *gorm.DB
		if action == "grant" {
			change = tx.Exec("INSERT INTO administrator_applications VALUES (?,?) ON CONFLICT DO NOTHING", id, app)
		} else {
			change = tx.Exec("DELETE FROM administrator_applications WHERE administrator_id=? AND application_id=?", id, app)
		}
		if change.Error != nil || change.RowsAffected == 0 {
			return change.Error
		}
		return auditAdmin(tx, c, "account.application."+action, strconv.FormatInt(id, 10)+"/"+strconv.FormatInt(app, 10))
	})
	if err != nil {
		result(c, err)
		return
	}
	c.Redirect(303, "/admin/administrators")
}

func (s *server) revokeAccountSessions(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		result(c, tickets.ErrInvalid)
		return
	}
	err = s.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("DELETE FROM sessions WHERE administrator_id=?", id).Error; err != nil {
			return err
		}
		return auditAdmin(tx, c, "account.sessions.revoke", strconv.FormatInt(id, 10))
	})
	if err != nil {
		result(c, err)
		return
	}
	c.Redirect(303, "/admin/administrators")
}

func (s *server) revokeOtherSessions(c *gin.Context) {
	current := currentSession(c)
	raw, _ := c.Cookie("supportops_admin")
	err := s.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("DELETE FROM sessions WHERE administrator_id=? AND digest<>?", current.AdministratorID, security.Digest(raw)).Error; err != nil {
			return err
		}
		return auditAdmin(tx, c, "account.sessions.revoke_others", strconv.FormatInt(current.AdministratorID, 10))
	})
	if err != nil {
		result(c, err)
		return
	}
	c.Redirect(303, "/admin")
}
