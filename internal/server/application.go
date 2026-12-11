package server

import (
	"errors"
	"fmt"
	"github.com/alexandrebouttierdev/supportaps/internal/notifications"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/alexandrebouttierdev/supportaps/internal/tickets"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type branding struct {
	Description, PrimaryColor, SecondaryColor, LogoType, FaviconType string
	ArchivedAt                                                       *int64
	NotifyCustomer                                                   bool
}

var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func (s *server) applicationSettings(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("application"), 10, 64)
	var app application
	db := s.db.WithContext(c.Request.Context())
	if err := db.Table("applications").Where("id=?", id).Take(&app).Error; err != nil {
		result(c, err)
		return
	}
	var settings = branding{PrimaryColor: "#4338ca", SecondaryColor: "#eef2ff", NotifyCustomer: true}
	err := db.Table("application_settings").Select("description,primary_color,secondary_color,logo_type,favicon_type,archived_at,notify_customer").Where("application_id=?", id).Take(&settings).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		result(c, err)
		return
	}
	var domains []struct {
		Host      string
		IsPrimary bool
	}
	if err := db.Table("application_domains").Where("application_id=?", id).Order("is_primary DESC,host").Limit(100).Find(&domains).Error; err != nil {
		result(c, err)
		return
	}
	categories, labels, err := s.tickets.Taxonomy(c.Request.Context(), tickets.Scope{ApplicationID: id, Staff: true})
	if err != nil {
		result(c, err)
		return
	}
	responses, err := s.tickets.Responses(c.Request.Context(), tickets.Scope{ApplicationID: id, Staff: true})
	if err != nil {
		result(c, err)
		return
	}
	var smtp notifications.Override
	overrides := false
	if s.config.Mailer != nil {
		smtp, err = s.config.Mailer.LoadOverride(c.Request.Context(), db, id)
		if err != nil {
			result(c, err)
			return
		}
		smtp.Password = ""
		overrides = s.config.Mailer.ApprovesOverrides()
	}
	c.HTML(200, "application_settings", withShell(c, gin.H{"SMTP": smtp, "MailEnabled": s.config.Mailer != nil, "OverrideEnabled": overrides, "App": app, "Brand": settings, "Domains": domains, "Categories": categories, "Labels": labels, "Responses": responses, "CSRF": currentSession(c).CSRF}))
}

func (s *server) saveApplicationSettings(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("application"), 10, 64)
	action := c.PostForm("action")
	name := strings.TrimSpace(c.PostForm("name"))
	description := strings.TrimSpace(c.PostForm("description"))
	primary, secondary := c.PostForm("primary_color"), c.PostForm("secondary_color")
	if id <= 0 {
		result(c, tickets.ErrInvalid)
		return
	}
	err := s.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var app application
		if err := tx.Table("applications").Where("id=?", id).Take(&app).Error; err != nil {
			return err
		}
		if err := tx.Exec("INSERT INTO application_settings(application_id) VALUES(?) ON CONFLICT DO NOTHING", id).Error; err != nil {
			return err
		}
		switch action {
		case "save":
			if name == "" || len(name) > 100 || len(description) > 2000 || !colorPattern.MatchString(primary) || !colorPattern.MatchString(secondary) {
				return tickets.ErrInvalid
			}
			if err := tx.Exec("UPDATE applications SET name=? WHERE id=?", name, id).Error; err != nil {
				return err
			}
			if err := tx.Exec("UPDATE application_settings SET description=?,primary_color=?,secondary_color=?,notify_customer=? WHERE application_id=?", description, primary, secondary, c.PostForm("notify_customer") == "1", id).Error; err != nil {
				return err
			}
		case "archive":
			if c.PostForm("confirm") != "1" {
				return tickets.ErrInvalid
			}
			if err := tx.Exec("UPDATE applications SET active=0 WHERE id=?", id).Error; err != nil {
				return err
			}
			if err := tx.Exec("UPDATE application_settings SET archived_at=unixepoch() WHERE application_id=?", id).Error; err != nil {
				return err
			}
		case "unarchive":
			if err := tx.Exec("UPDATE application_settings SET archived_at=NULL WHERE application_id=?", id).Error; err != nil {
				return err
			}
		case "primary-domain":
			host := c.PostForm("host")
			var found int64
			if err := tx.Table("application_domains").Where("application_id=? AND host=?", id, host).Count(&found).Error; err != nil {
				return err
			}
			if found != 1 {
				return gorm.ErrRecordNotFound
			}
			if err := tx.Exec("UPDATE application_domains SET is_primary=0 WHERE application_id=? AND is_primary=1", id).Error; err != nil {
				return err
			}
			if err := tx.Exec("UPDATE application_domains SET is_primary=1 WHERE application_id=? AND host=?", id, host).Error; err != nil {
				return err
			}
		default:
			return tickets.ErrInvalid
		}
		return auditAdmin(tx, c, "application."+action, strconv.FormatInt(id, 10))
	})
	if err != nil {
		result(c, err)
		return
	}
	c.Redirect(303, "/admin/applications/"+strconv.FormatInt(id, 10)+"/settings")
}

func (s *server) saveBranding(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("application"), 10, 64)
	kind := c.PostForm("kind")
	if kind != "logo" && kind != "favicon" {
		result(c, tickets.ErrInvalid)
		return
	}
	header, err := c.FormFile("image")
	if err != nil || header.Size < 1 || header.Size > 256<<10 {
		result(c, tickets.ErrInvalid)
		return
	}
	file, err := header.Open()
	if err != nil {
		result(c, err)
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, (256<<10)+1))
	if err != nil || len(data) > 256<<10 {
		result(c, tickets.ErrInvalid)
		return
	}
	media := http.DetectContentType(data)
	if media != "image/png" && media != "image/jpeg" && media != "image/webp" {
		fail(c, 415, "Format d’image refusé.")
		return
	}
	err = s.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var app application
		if err := tx.Table("applications").Where("id=?", id).Take(&app).Error; err != nil {
			return err
		}
		if err := tx.Exec("INSERT INTO application_settings(application_id) VALUES(?) ON CONFLICT DO NOTHING", id).Error; err != nil {
			return err
		}
		query := "UPDATE application_settings SET logo=?,logo_type=? WHERE application_id=?"
		if kind == "favicon" {
			query = "UPDATE application_settings SET favicon=?,favicon_type=? WHERE application_id=?"
		}
		if err := tx.Exec(query, data, media, id).Error; err != nil {
			return err
		}
		return auditAdmin(tx, c, "application.branding", strconv.FormatInt(id, 10))
	})
	if err != nil {
		result(c, err)
		return
	}
	c.Redirect(303, "/admin/applications/"+strconv.FormatInt(id, 10)+"/settings")
}

func (s *server) portalBranding(c *gin.Context) {
	app := c.MustGet("application").(application)
	db := s.db.WithContext(c.Request.Context()).Table("application_settings").Where("application_id=?", app.ID)
	switch c.Param("name") {
	case "theme.css":
		settings := branding{PrimaryColor: "#4338ca", SecondaryColor: "#eef2ff"}
		err := db.Select("primary_color,secondary_color").Take(&settings).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			result(c, err)
			return
		}
		if !colorPattern.MatchString(settings.PrimaryColor) || !colorPattern.MatchString(settings.SecondaryColor) {
			result(c, tickets.ErrInvalid)
			return
		}
		c.Data(200, "text/css; charset=utf-8", fmt.Appendf(nil, ".portal-title{border-inline-start:6px solid %s;padding-inline-start:.75rem}.portal-banner{background:%s;color:#111827}", settings.PrimaryColor, settings.SecondaryColor))
	case "logo", "favicon":
		selector := "logo AS data,logo_type AS media"
		if c.Param("name") == "favicon" {
			selector = "favicon AS data,favicon_type AS media"
		}
		var image struct {
			Data  []byte
			Media string
		}
		if err := db.Select(selector).Take(&image).Error; err != nil {
			result(c, err)
			return
		}
		if len(image.Data) == 0 {
			fail(c, 404, "Image indisponible.")
			return
		}
		c.Data(200, image.Media, image.Data)
	default:
		fail(c, 404, "Ressource introuvable.")
	}
}

func (s *server) saveTaxonomy(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("application"), 10, 64)
	err := s.tickets.SaveTaxonomy(c.Request.Context(), tickets.Scope{ApplicationID: id, Staff: true, ActorID: currentSession(c).AdministratorID}, c.PostForm("kind"), c.PostForm("slug"), c.PostForm("label"))
	if err != nil {
		result(c, err)
		return
	}
	c.Redirect(303, "/admin/applications/"+strconv.FormatInt(id, 10)+"/settings")
}

func (s *server) saveResponse(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("application"), 10, 64)
	err := s.tickets.SaveResponse(c.Request.Context(), tickets.Scope{ApplicationID: id, Staff: true, ActorID: currentSession(c).AdministratorID}, c.PostForm("title"), c.PostForm("body"))
	if err != nil {
		result(c, err)
		return
	}
	c.Redirect(303, "/admin/applications/"+strconv.FormatInt(id, 10)+"/settings")
}
