package server

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/alexandrebouttierdev/supportaps/internal/security"
	"github.com/alexandrebouttierdev/supportaps/internal/tickets"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
var errInvalidFactor = errors.New("facteur invalide")
var prefixPattern = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}$`)

type administrator struct {
	ID                        int64
	Email, PasswordHash, Role string
	TOTPSecret                string
}
type session struct {
	AdministratorID int64
	CSRF, Role      string
}

// Bootstrap crée le premier compte dans une transaction exclusive en écriture.
func Bootstrap(db *gorm.DB, email, password string) error {
	return bootstrap(db, email, password, "", nil)
}

// BootstrapTOTP crée le premier compte et produit des codes d'urgence à usage unique.
func BootstrapTOTP(db *gorm.DB, email, password string, vault *security.Vault) (string, []string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	secret := security.NewTOTP()
	codes := make([]string, 8)
	for index := range codes {
		codes[index] = security.Token()
	}
	if err := bootstrap(db, email, password, vault.Seal(secret, email), codes); err != nil {
		return "", nil, err
	}
	return secret, codes, nil
}

func bootstrap(db *gorm.DB, email, password, encrypted string, codes []string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 254 {
		return errors.New("adresse email invalide")
	}
	hash, err := security.HashPassword(password)
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("administrators").Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return errors.New("installation déjà initialisée")
		}
		var id int64
		if err := tx.Raw("INSERT INTO administrators(email,password_hash,role,totp_secret) VALUES(?,?,'super',?) RETURNING id", email, hash, encrypted).Scan(&id).Error; err != nil {
			return err
		}
		for _, code := range codes {
			if err := tx.Exec("INSERT INTO administrator_recovery_codes VALUES(?,?)", security.Digest(code), id).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *server) loginForm(c *gin.Context) {
	if c.GetString("host") != s.config.AdminHost {
		fail(c, 404, "Page introuvable.")
		return
	}
	challenge := security.Token()
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie("supportops_login", challenge, 600, "/admin/login", "", s.config.Secure, true)
	c.HTML(200, "login", gin.H{"CSRF": challenge, "TOTP": s.config.Vault != nil})
}

func (s *server) login(c *gin.Context) {
	if c.GetString("host") != s.config.AdminHost {
		fail(c, 404, "Page introuvable.")
		return
	}
	challenge, _ := c.Cookie("supportops_login")
	if len(challenge) != 43 || subtle.ConstantTimeCompare([]byte(challenge), []byte(c.PostForm("csrf"))) != 1 {
		fail(c, 403, "Formulaire expiré.")
		return
	}
	now := time.Now()
	select {
	case s.loginSlots <- struct{}{}:
		defer func() { <-s.loginSlots }()
	default:
		fail(c, 429, "Patientez avant de réessayer.")
		return
	}
	if now.UnixNano() < s.loginUntil.Load() {
		fail(c, 429, "Patientez avant de réessayer.")
		return
	}
	s.loginUntil.Store(now.Add(time.Second).UnixNano())
	var admin administrator
	db := s.db.WithContext(c.Request.Context())
	email := strings.ToLower(strings.TrimSpace(c.PostForm("email")))
	if len(email) > 254 {
		email = email[:254]
	}
	bucket := security.Digest(email)
	allowed, err := consumeAuthLimit(db, "staff", bucket, now.Unix(), 900, 8)
	if err != nil {
		result(c, err)
		return
	}
	if !allowed {
		c.Header("Retry-After", "900")
		fail(c, 429, "Patientez avant de réessayer.")
		return
	}
	err = db.Table("administrators").Where("email=?", email).Take(&admin).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		result(c, err)
		return
	}
	if !security.CheckPassword(c.PostForm("password"), admin.PasswordHash) {
		if err := db.Exec("INSERT INTO audit_logs(actor,action,target,created_at) VALUES('anonymous','login.failed','',?)", now.Unix()).Error; err != nil {
			result(c, err)
			return
		}
		fail(c, 401, "Identifiants invalides.")
		return
	}
	token, csrf := security.Token(), security.Token()
	previous, _ := c.Cookie("supportops_admin")
	err = db.Transaction(func(tx *gorm.DB) error {
		if admin.TOTPSecret != "" || s.config.Secure {
			if s.config.Vault == nil || admin.TOTPSecret == "" {
				return errInvalidFactor
			}
			secret, err := s.config.Vault.Open(admin.TOTPSecret, admin.Email)
			if err != nil {
				return err
			}
			code := strings.TrimSpace(c.PostForm("otp"))
			if step, ok := security.TOTP(secret, code, now); ok {
				write := tx.Exec("UPDATE administrators SET totp_step=? WHERE id=? AND totp_step<?", step, admin.ID, step)
				if write.Error != nil {
					return write.Error
				}
				if write.RowsAffected == 0 {
					return errInvalidFactor
				}
			} else {
				if len(code) != 43 {
					return errInvalidFactor
				}
				write := tx.Exec("DELETE FROM administrator_recovery_codes WHERE digest=? AND administrator_id=?", security.Digest(code), admin.ID)
				if write.Error != nil {
					return write.Error
				}
				if write.RowsAffected == 0 {
					return errInvalidFactor
				}
			}
		}
		if err := tx.Exec("DELETE FROM sessions WHERE expires_at<=? OR digest=?", now.Unix(), security.Digest(previous)).Error; err != nil {
			return err
		}
		if err := tx.Exec("INSERT INTO sessions VALUES(?,?,?,?,?)", security.Digest(token), admin.ID, s.config.AdminHost, csrf, now.Add(12*time.Hour).Unix()).Error; err != nil {
			return err
		}
		if err := tx.Exec("DELETE FROM authentication_limits WHERE scope='staff' AND bucket=?", bucket).Error; err != nil {
			return err
		}
		return tx.Exec("INSERT INTO audit_logs(actor,action,target,created_at) VALUES(?,'login.success','',?)", strconv.FormatInt(admin.ID, 10), now.Unix()).Error
	})
	if errors.Is(err, errInvalidFactor) {
		if logErr := db.Exec("INSERT INTO audit_logs(actor,action,target,created_at) VALUES(?,'login.factor_failed','',?)", strconv.FormatInt(admin.ID, 10), now.Unix()).Error; logErr != nil {
			result(c, logErr)
			return
		}
		fail(c, 401, "Identifiants invalides.")
		return
	}
	if err != nil {
		result(c, err)
		return
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie("supportops_login", "", -1, "/admin/login", "", s.config.Secure, true)
	c.SetCookie("supportops_admin", token, 43200, "/admin", "", s.config.Secure, true)
	c.Redirect(303, "/admin")
}

func (s *server) session(c *gin.Context) {
	if c.GetString("host") != s.config.AdminHost {
		fail(c, 404, "Page introuvable.")
		return
	}
	raw, _ := c.Cookie("supportops_admin")
	var current session
	err := s.db.WithContext(c.Request.Context()).Table("sessions s").Select("s.administrator_id,s.csrf,a.role").
		Joins("JOIN administrators a ON a.id=s.administrator_id").
		Where("s.digest=? AND s.host=? AND s.expires_at>?", security.Digest(raw), s.config.AdminHost, time.Now().Unix()).Take(&current).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.Redirect(303, "/admin/login")
		c.Abort()
		return
	}
	if err != nil {
		result(c, err)
		return
	}
	if c.Request.Method == "POST" && !attachmentForm(c) && subtle.ConstantTimeCompare([]byte(current.CSRF), []byte(c.PostForm("csrf"))) != 1 {
		fail(c, 403, "Formulaire expiré.")
		return
	}
	c.Set("session", current)
	c.Next()
}

func (s *server) logout(c *gin.Context) {
	raw, _ := c.Cookie("supportops_admin")
	if err := s.db.WithContext(c.Request.Context()).Exec("DELETE FROM sessions WHERE digest=?", security.Digest(raw)).Error; err != nil {
		result(c, err)
		return
	}
	c.SetCookie("supportops_admin", "", -1, "/admin", "", s.config.Secure, true)
	c.Redirect(303, "/admin/login")
}

// visibleApplications liste les applications du périmètre, avec leur domaine principal.
func (s *server) visibleApplications(c *gin.Context, offset int) ([]application, error) {
	var apps []application
	current := currentSession(c)
	db := s.db.WithContext(c.Request.Context())
	query := db.Table("applications a").Select("a.*,d.host").Joins("JOIN application_domains d ON d.application_id=a.id AND d.is_primary=1")
	if !current.manageApplications() {
		query = query.Where("a.id IN (?)", applicationAccess(db, current.AdministratorID))
	}
	err := query.Order("a.id").Limit(50).Offset(offset).Find(&apps).Error
	return apps, err
}

func (s *server) dashboard(c *gin.Context) {
	var apps []application
	current := currentSession(c)
	db := s.db.WithContext(c.Request.Context())
	applications := db.Table("applications a").Select("a.*,d.host").Joins("JOIN application_domains d ON d.application_id=a.id AND d.is_primary=1")
	if !current.manageApplications() {
		applications = applications.Where("a.id IN (?)", applicationAccess(db, current.AdministratorID))
	}
	appPage := 0
	if c.Request.URL.Path == "/admin/applications" {
		appPage = page(c)
	}
	if err := applications.Order("a.id").Limit(50).Offset(appPage * 50).Find(&apps).Error; err != nil {
		result(c, err)
		return
	}
	var keys []struct {
		ID, ApplicationID int64
		Permissions       string
	}
	if current.manageApplications() && c.Request.URL.Path == "/admin/applications" {
		if err := db.Table("api_keys").Select("id,application_id,permissions").Where("revoked_at IS NULL").Order("id DESC").Limit(50).Offset(page(c) * 50).Find(&keys).Error; err != nil {
			result(c, err)
			return
		}
	}
	if c.Request.URL.Path == "/admin/applications" {
		c.HTML(200, "applications_overview", withShell(c, gin.H{"Apps": apps, "Keys": keys, "CanManage": current.manageApplications(), "CSRF": current.CSRF, "Next": page(c) + 1, "Previous": page(c) - 1, "HasPrevious": page(c) > 0, "HasNext": len(apps) == 50 || len(keys) == 50}))
		return
	}
	var rows []struct {
		ID, Number, Kind, Subject, Status, Priority string
		ApplicationName, DisplayDate                string
		ApplicationID, CreatedAt                    int64
	}
	ticketQuery := db.Table("tickets")
	if !current.manageApplications() {
		ticketQuery = ticketQuery.Where("application_id IN (?)", applicationAccess(db, current.AdministratorID))
	}
	ticketQuery, filters, err := s.filterTickets(c, ticketQuery)
	if err != nil {
		result(c, err)
		return
	}
	stats, err := s.summary(ticketQuery)
	if err != nil {
		result(c, err)
		return
	}
	ordering := "created_at DESC,id DESC"
	if filters.Sort == "oldest" {
		ordering = "created_at,id"
	}
	if filters.Sort == "due" {
		ordering = "(due_at IS NULL),due_at,id"
	}
	if err := ticketQuery.Session(&gorm.Session{}).Select("tickets.*, (SELECT name FROM applications WHERE id=tickets.application_id) AS application_name").Order(ordering).Limit(50).Offset(page(c) * 50).Find(&rows).Error; err != nil {
		result(c, err)
		return
	}
	for index := range rows {
		rows[index].DisplayDate = time.Unix(rows[index].CreatedAt, 0).In(s.config.Location).Format("02/01/2006")
	}
	var upcoming []struct {
		ID, Number, Subject  string
		ApplicationID, DueAt int64
		Display              string
	}
	if err := ticketQuery.Session(&gorm.Session{}).Where("status NOT IN ('RESOLVED','CLOSED') AND due_at>=?", time.Now().Unix()).
		Order("due_at,id").Limit(5).Scan(&upcoming).Error; err != nil {
		result(c, err)
		return
	}
	for index := range upcoming {
		upcoming[index].Display = time.Unix(upcoming[index].DueAt, 0).In(s.config.Location).Format("02/01/2006 15:04")
	}
	var breakdown []struct {
		Name  string
		Count int64
	}
	if err := ticketQuery.Session(&gorm.Session{}).Select("applications.name,COUNT(*) AS count").
		Joins("JOIN (SELECT id AS app_id,name FROM applications) applications ON applications.app_id=tickets.application_id").Group("tickets.application_id,applications.name").
		Order("count DESC,applications.name").Limit(20).Scan(&breakdown).Error; err != nil {
		result(c, err)
		return
	}
	values := c.Request.URL.Query()
	values.Set("page", strconv.Itoa(page(c)+1))
	hasNext := int64(page(c))*50+int64(len(rows)) < stats.Total
	previous := c.Request.URL.Query()
	if page(c) > 0 {
		previous.Set("page", strconv.Itoa(page(c)-1))
	}
	rate := 0.0
	if stats.Total > 0 {
		rate = 100 * float64(stats.Resolved+stats.Closed) / float64(stats.Total)
	}
	c.HTML(200, "dashboard", withShell(c, gin.H{"Apps": apps, "Keys": keys, "Tickets": rows, "Stats": stats, "Filters": filters, "Upcoming": upcoming, "Breakdown": breakdown,
		"Rate": strconv.FormatFloat(rate, 'f', 1, 64), "FirstReply": averageHours(stats.FirstReplySeconds), "Resolution": averageHours(stats.ResolutionSeconds),
		"CSRF": current.CSRF, "NextQuery": values.Encode(), "HasNext": hasNext, "HasPrevious": page(c) > 0, "PreviousQuery": previous.Encode(), "CanManage": current.manageApplications(), "CanWrite": current.writeTickets(), "CanGrant": current.Role == "super"}))

}

// newTicketForm affiche la création sur sa propre page.
func (s *server) newTicketForm(c *gin.Context) {
	apps, err := s.visibleApplications(c, 0)
	if err != nil {
		result(c, err)
		return
	}
	current := currentSession(c)
	c.HTML(200, "ticket_new", withShell(c, gin.H{"Apps": apps, "CSRF": current.CSRF, "Title": "Nouveau ticket", "CanManage": current.manageApplications()}))
}

func (s *server) newApplication(c *gin.Context) {
	name := strings.TrimSpace(c.PostForm("name"))
	slug, prefix := c.PostForm("slug"), c.PostForm("prefix")
	domain := c.PostForm("host")
	if name == "" || len(name) > 100 || !slugPattern.MatchString(slug) || !prefixPattern.MatchString(prefix) || security.Host(domain) != domain || domain == "" || domain == s.config.AdminHost {
		result(c, tickets.ErrInvalid)
		return
	}
	err := s.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var existing int64
		if err := tx.Raw("SELECT (SELECT count(*) FROM applications WHERE slug=? OR prefix=?) + (SELECT count(*) FROM application_domains WHERE host=?)", slug, prefix, domain).Scan(&existing).Error; err != nil {
			return err
		}
		if existing != 0 {
			return tickets.ErrConflict
		}
		var id int64
		if err := tx.Raw("INSERT INTO applications(name,slug,prefix) VALUES(?,?,?) RETURNING id", name, slug, prefix).Scan(&id).Error; err != nil {
			return err
		}
		return tx.Exec("INSERT INTO application_domains VALUES(?,?,1)", domain, id).Error
	})
	if err != nil {
		result(c, err)
		return
	}
	c.Redirect(303, "/admin/applications")
}

func (s *server) newKey(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("application"), 10, 64)
	var app application
	db := s.db.WithContext(c.Request.Context())
	if err := db.Table("applications").Where("id=? AND active=1", id).Take(&app).Error; err != nil {
		result(c, err)
		return
	}
	permissions := c.PostForm("permissions")
	if permissions != "read" && permissions != "read,write" {
		result(c, tickets.ErrInvalid)
		return
	}
	token := security.Token()
	if err := db.Exec("INSERT INTO api_keys(application_id,digest,permissions) VALUES(?,?,?)", id, security.Digest(token), permissions).Error; err != nil {
		result(c, err)
		return
	}
	c.HTML(201, "key", withShell(c, gin.H{"Secret": token}))
}

func (s *server) revokeKey(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("key"), 10, 64)
	write := s.db.WithContext(c.Request.Context()).Exec("UPDATE api_keys SET revoked_at=? WHERE id=? AND revoked_at IS NULL", time.Now().Unix(), id)
	if write.Error != nil {
		result(c, write.Error)
		return
	}
	if write.RowsAffected == 0 {
		result(c, gorm.ErrRecordNotFound)
		return
	}
	c.Redirect(303, "/admin/applications")
}

func (s *server) newTicket(c *gin.Context) {
	input := tickets.Input{Email: c.PostForm("email"), Subject: c.PostForm("subject"), Message: c.PostForm("message"), Category: c.PostForm("category")}
	scope, ok := s.staffScope(c)
	if !ok {
		return
	}
	ticket, _, err := s.tickets.Create(c.Request.Context(), scope, input, c.PostForm("kind"), "admin", 0, "")
	if err != nil {
		result(c, err)
		return
	}
	c.Redirect(303, "/admin/tickets/"+ticket.ID+"?app="+strconv.FormatInt(scope.ApplicationID, 10))
}

func staffTicketPath(id string, app int64, edit bool) string {
	path := "/admin/tickets/" + id
	if edit {
		path += "/edit"
	}
	return path + "?app=" + strconv.FormatInt(app, 10)
}

// ticketView charge les données communes à la fiche et à la modification.
func (s *server) ticketView(c *gin.Context) (gin.H, bool) {
	scope, ok := s.staffScope(c)
	if !ok {
		return nil, false
	}
	ticket, err := s.tickets.Get(c.Request.Context(), scope, c.Param("id"))
	if err != nil {
		result(c, err)
		return nil, false
	}
	messages, err := s.tickets.Messages(c.Request.Context(), scope, ticket.ID, page(c))
	if err != nil {
		result(c, err)
		return nil, false
	}
	files, err := s.listAttachments(c, scope, ticket.ID)
	if err != nil {
		result(c, err)
		return nil, false
	}
	checklist, history, linked, err := s.tickets.Workflow(c.Request.Context(), scope, ticket.ID)
	if err != nil {
		result(c, err)
		return nil, false
	}
	assignees, err := s.tickets.Assignees(c.Request.Context(), scope)
	if err != nil {
		result(c, err)
		return nil, false
	}
	var due, dueDisplay string
	var assigned int64
	if ticket.AssignedTo != nil {
		assigned = *ticket.AssignedTo
	}
	if ticket.DueAt != nil {
		local := time.Unix(*ticket.DueAt, 0).In(s.config.Location)
		due = local.Format(formTimeLayout)
		dueDisplay = local.Format("02/01/2006 15:04")
	}
	categories, availableLabels, err := s.tickets.Taxonomy(c.Request.Context(), scope)
	if err != nil {
		result(c, err)
		return nil, false
	}
	labels, err := s.tickets.Labels(c.Request.Context(), scope, ticket.ID)
	if err != nil {
		result(c, err)
		return nil, false
	}
	responses, err := s.tickets.Responses(c.Request.Context(), scope)
	if err != nil {
		result(c, err)
		return nil, false
	}
	return withShell(c, gin.H{"Files": files, "Categories": categories, "Labels": labels, "AvailableLabels": availableLabels, "Responses": responses, "Checklist": checklist, "History": history, "Linked": linked, "Assignees": assignees, "Assigned": assigned, "Due": due, "DueDisplay": dueDisplay, "Location": s.config.Location.String(), "Ticket": ticket, "Messages": messages, "App": scope.ApplicationID, "CSRF": currentSession(c).CSRF, "CanWrite": currentSession(c).writeTickets()}), true
}

func (s *server) staffTicket(c *gin.Context) {
	data, ok := s.ticketView(c)
	if !ok {
		return
	}
	data["Title"] = data["Ticket"].(tickets.Ticket).Number
	c.HTML(200, "ticket", data)
}

func (s *server) editTicket(c *gin.Context) {
	data, ok := s.ticketView(c)
	if !ok {
		return
	}
	data["Title"] = "Modifier " + data["Ticket"].(tickets.Ticket).Number
	c.HTML(200, "ticket_edit", data)
}

func (s *server) staffReply(c *gin.Context) {
	scope, ok := s.staffScope(c)
	if !ok {
		return
	}
	err := s.tickets.Reply(c.Request.Context(), scope, c.Param("id"), c.PostForm("message"), c.PostForm("internal") == "1")
	if err != nil {
		result(c, err)
		return
	}
	c.Redirect(303, "/admin/tickets/"+c.Param("id")+"?app="+strconv.FormatInt(scope.ApplicationID, 10))
}

func (s *server) staffStatus(c *gin.Context) {
	scope, ok := s.staffScope(c)
	if !ok {
		return
	}
	err := s.tickets.Transition(c.Request.Context(), scope, c.Param("id"), c.PostForm("status"))
	if err != nil {
		result(c, err)
		return
	}
	c.Redirect(303, staffTicketPath(c.Param("id"), scope.ApplicationID, c.PostForm("return") == "edit"))
}

func (s *server) addDomain(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("application"), 10, 64)
	domain := c.PostForm("host")
	if id <= 0 || domain == "" || domain != security.Host(domain) || domain == s.config.AdminHost {
		result(c, tickets.ErrInvalid)
		return
	}
	err := s.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var app application
		if err := tx.Table("applications").Where("id=?", id).Take(&app).Error; err != nil {
			return err
		}
		op := tx.Exec("INSERT INTO application_domains VALUES(?,?,0) ON CONFLICT(host) DO NOTHING", domain, id)
		if op.Error != nil {
			return op.Error
		}
		if op.RowsAffected == 0 {
			return tickets.ErrConflict
		}
		return auditAdmin(tx, c, "application.domain", strconv.FormatInt(id, 10))
	})
	if err != nil {
		result(c, err)
		return
	}
	c.Redirect(303, "/admin/applications")
}

func (s *server) setApplicationActive(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("application"), 10, 64)
	active := c.PostForm("active")
	if id <= 0 || (active != "0" && active != "1") {
		result(c, tickets.ErrInvalid)
		return
	}
	err := s.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		op := tx.Exec("UPDATE applications SET active=? WHERE id=? AND NOT EXISTS (SELECT 1 FROM application_settings WHERE application_id=? AND archived_at IS NOT NULL)", active, id, id)
		if op.Error != nil {
			return op.Error
		}
		if op.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return auditAdmin(tx, c, "application.active", strconv.FormatInt(id, 10))
	})
	if err != nil {
		result(c, err)
		return
	}
	c.Redirect(303, "/admin/applications")
}

func auditAdmin(tx *gorm.DB, c *gin.Context, action, target string) error {
	actor := strconv.FormatInt(c.MustGet("session").(session).AdministratorID, 10)
	return tx.Exec("INSERT INTO audit_logs(actor,action,target,created_at) VALUES(?,?,?,unixepoch())", actor, action, target).Error
}

type boardColumn struct {
	Status, Label string
	Tickets       []tickets.Ticket
}

func boardColumns() []boardColumn {
	return []boardColumn{{Status: "OPEN", Label: "Nouveaux"}, {Status: "IN_PROGRESS", Label: "En cours"},
		{Status: "WAITING_CUSTOMER", Label: "En attente du client"}, {Status: "WAITING_INTERNAL", Label: "En attente interne"},
		{Status: "RESOLVED", Label: "Résolus"}, {Status: "CLOSED", Label: "Fermés"}, {Status: "REOPENED", Label: "Rouverts"}}
}

func (s *server) kanban(c *gin.Context) {
	scope, ok := s.staffScope(c)
	if !ok {
		return
	}
	var app application
	if err := s.db.WithContext(c.Request.Context()).Table("applications").Where("id=?", scope.ApplicationID).Take(&app).Error; err != nil {
		result(c, err)
		return
	}
	columns := boardColumns()
	for index := range columns {
		items, err := s.tickets.List(c.Request.Context(), scope, columns[index].Status, page(c))
		if err != nil {
			result(c, err)
			return
		}
		columns[index].Tickets = items
	}
	c.HTML(200, "kanban", withShell(c, gin.H{"App": app, "Columns": columns, "CSRF": currentSession(c).CSRF, "Next": page(c) + 1, "CanWrite": currentSession(c).writeTickets()}))
}

func (s *server) kanbanMove(c *gin.Context) {
	scope, ok := s.staffScope(c)
	if !ok {
		return
	}
	if err := s.tickets.Transition(c.Request.Context(), scope, c.Param("id"), c.PostForm("status")); err != nil {
		result(c, err)
		return
	}
	c.Redirect(303, "/admin/kanban?app="+strconv.FormatInt(scope.ApplicationID, 10))
}
