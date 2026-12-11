package server

import (
	"strconv"

	"github.com/alexandrebouttierdev/supportaps/internal/privacy"
	"github.com/gin-gonic/gin"
)

func (s *server) portalPrivacy(c *gin.Context) {
	scope := portalScope(c)
	service := privacy.Service{DB: s.db}
	requested, err := service.HasRequest(c.Request.Context(), scope.ApplicationID, scope.CustomerID)
	if err != nil {
		result(c, err)
		return
	}
	c.HTML(200, "privacy_portal", gin.H{"Requested": requested, "CSRF": c.MustGet("portal_session").(portalSession).CSRF})
}

func (s *server) requestPrivacy(c *gin.Context) {
	if c.PostForm("confirm") != "1" {
		fail(c, 400, "Confirmez votre demande de suppression.")
		return
	}
	scope := portalScope(c)
	if err := (privacy.Service{DB: s.db}).Request(c.Request.Context(), scope.ApplicationID, scope.CustomerID); err != nil {
		result(c, err)
		return
	}
	c.Redirect(303, "/privacy")
}

func (s *server) exportPrivacy(c *gin.Context) {
	select {
	case s.exports <- struct{}{}:
		defer func() { <-s.exports }()
	default:
		fail(c, 429, "Trop d’exports simultanés.")
		return
	}
	scope := portalScope(c)
	ticketPage, ticketErr := strconv.Atoi(c.PostForm("tickets_page"))
	messagesPage, messageErr := strconv.Atoi(c.PostForm("messages_page"))
	if ticketErr != nil || messageErr != nil || ticketPage < 0 || messagesPage < 0 || ticketPage > 10000 || messagesPage > 10000 {
		fail(c, 400, "Numéro de page invalide.")
		return
	}
	service := privacy.Service{DB: s.db}
	data, err := service.ExportPage(c.Request.Context(), scope.ApplicationID, scope.CustomerID, ticketPage, messagesPage)
	if err != nil {
		result(c, err)
		return
	}
	if err := service.RecordExport(c.Request.Context(), "customer", scope.ApplicationID, scope.CustomerID); err != nil {
		result(c, err)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="supportops-donnees.json"`)
	c.JSON(200, data)
}

func (s *server) adminPrivacy(c *gin.Context) {
	requests, err := (privacy.Service{DB: s.db}).Requests(c.Request.Context(), page(c))
	if err != nil {
		result(c, err)
		return
	}
	c.HTML(200, "privacy_admin", withShell(c, gin.H{"Requests": requests, "CSRF": currentSession(c).CSRF, "Next": page(c) + 1}))
}

func (s *server) erasePrivacy(c *gin.Context) {
	app, appErr := strconv.ParseInt(c.PostForm("app"), 10, 64)
	customer, customerErr := strconv.ParseInt(c.PostForm("customer"), 10, 64)
	if appErr != nil || customerErr != nil || app <= 0 || customer <= 0 || c.PostForm("confirm") != "1" {
		fail(c, 400, "Confirmez la suppression pour ce client.")
		return
	}
	actor := strconv.FormatInt(currentSession(c).AdministratorID, 10)
	if err := (privacy.Service{DB: s.db}).Erase(c.Request.Context(), actor, app, customer); err != nil {
		result(c, err)
		return
	}
	c.Redirect(303, "/admin/privacy")
}
