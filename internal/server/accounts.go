package server

import (
	"errors"
	"net/mail"
	"strconv"
	"strings"

	"github.com/alexandrebouttierdev/supportaps/internal/security"
	"github.com/alexandrebouttierdev/supportaps/internal/tickets"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ProvisionAccount crée un compte délégué avec un facteur et des codes distincts.
func ProvisionAccount(db *gorm.DB, email, password, role string, vault *security.Vault) (string, []string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 254 || (role != "admin" && role != "agent" && role != "reader") {
		return "", nil, tickets.ErrInvalid
	}
	hash, err := security.HashPassword(password)
	if err != nil {
		return "", nil, err
	}
	var secret, encrypted string
	var codes []string
	if vault != nil {
		secret = security.NewTOTP()
		encrypted = vault.Seal(secret, email)
		codes = make([]string, 8)
		for index := range codes {
			codes[index] = security.Token()
		}
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("administrators").Where("role='super'").Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return errors.New("initialisez d’abord le compte super administrateur")
		}
		var id int64
		op := tx.Raw("INSERT INTO administrators(email,password_hash,role,totp_secret) VALUES(?,?,?,?) ON CONFLICT(email) DO NOTHING RETURNING id", email, hash, role, encrypted).Scan(&id)
		if op.Error != nil {
			return op.Error
		}
		if id == 0 {
			return tickets.ErrConflict
		}
		for _, code := range codes {
			if err := tx.Exec("INSERT INTO administrator_recovery_codes VALUES(?,?)", security.Digest(code), id).Error; err != nil {
				return err
			}
		}
		return tx.Exec("INSERT INTO audit_logs(actor,action,target,created_at) VALUES('cli','account.create',?,unixepoch())", strconv.FormatInt(id, 10)).Error
	})
	if err != nil {
		return "", nil, err
	}
	return secret, codes, nil
}

// ResetAccountPassword réinitialise un mot de passe et révoque toutes les sessions du compte.
func ResetAccountPassword(db *gorm.DB, email, password string) error {
	hash, err := security.HashPassword(password)
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var account struct{ ID int64 }
		if err := tx.Table("administrators").Where("email=?", strings.ToLower(strings.TrimSpace(email))).Take(&account).Error; err != nil {
			return err
		}
		if err := updatePassword(tx, account.ID, hash); err != nil {
			return err
		}
		return tx.Exec("INSERT INTO audit_logs(actor,action,target,created_at) VALUES('cli','account.password.reset',?,unixepoch())", strconv.FormatInt(account.ID, 10)).Error
	})
}

func updatePassword(tx *gorm.DB, id int64, hash string) error {
	if err := tx.Exec("UPDATE administrators SET password_hash=? WHERE id=?", hash, id).Error; err != nil {
		return err
	}
	return tx.Exec("DELETE FROM sessions WHERE administrator_id=?", id).Error
}

func (s *server) accountPage(c *gin.Context) {
	c.HTML(200, "account", withShell(c, gin.H{"CSRF": currentSession(c).CSRF}))
}

func (s *server) accountPassword(c *gin.Context) {
	current := currentSession(c)
	select {
	case s.loginSlots <- struct{}{}:
		defer func() { <-s.loginSlots }()
	default:
		fail(c, 429, "Patientez avant de réessayer.")
		return
	}
	db := s.db.WithContext(c.Request.Context())
	var account administrator
	if err := db.Table("administrators").Where("id=?", current.AdministratorID).Take(&account).Error; err != nil {
		result(c, err)
		return
	}
	if !security.CheckPassword(c.PostForm("current_password"), account.PasswordHash) {
		fail(c, 403, "Mot de passe actuel incorrect.")
		return
	}
	newPassword := c.PostForm("password")
	if newPassword != c.PostForm("confirm_password") {
		fail(c, 400, "Les nouveaux mots de passe diffèrent.")
		return
	}
	hash, err := security.HashPassword(newPassword)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("administrators").Where("id=? AND password_hash=?", account.ID, account.PasswordHash).Count(&count).Error; err != nil {
			return err
		}
		if count != 1 {
			return tickets.ErrConflict
		}
		if err := updatePassword(tx, account.ID, hash); err != nil {
			return err
		}
		return auditAdmin(tx, c, "account.password.change", strconv.FormatInt(account.ID, 10))
	})
	if err != nil {
		result(c, err)
		return
	}
	c.SetCookie("supportops_admin", "", -1, "/admin", "", s.config.Secure, true)
	c.Redirect(303, "/admin/login")
}
