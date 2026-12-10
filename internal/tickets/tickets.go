// Package tickets applique le périmètre et les règles d'écriture du ticketing.
package tickets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/alexandrebouttierdev/supportaps/internal/security"
	"gorm.io/gorm"
)

var (
	ErrInvalid      = errors.New("données de ticket invalides")
	ErrConflict     = errors.New("opération incompatible avec l’état actuel")
	categoryPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)
)

type Service struct {
	DB        *gorm.DB
	SealEmail func(string) (string, error)
	AdminHost string
}

// Scope limite les opérations à un tenant et, si renseigné, à un client.
type Scope struct {
	ApplicationID int64
	CustomerID    int64
	Staff         bool
	ActorID       int64
}

type Input struct {
	ExternalUserID string            `json:"externalUserId"`
	Email          string            `json:"email"`
	Name           string            `json:"name"`
	Subject        string            `json:"subject"`
	Message        string            `json:"message"`
	Category       string            `json:"category"`
	Metadata       map[string]string `json:"metadata"`
}

type Ticket struct {
	ID          string `json:"id"`
	Number      string `json:"ticketNumber"`
	Kind        string `json:"type"`
	Subject     string `json:"subject"`
	Description string `json:"message"`
	Category    string `json:"category"`
	Priority    string `json:"priority"`
	Status      string `json:"status"`
	CreatedAt   int64  `json:"-" gorm:"autoCreateTime:false"`
	AssignedTo  *int64 `json:"-"`
	DueAt       *int64 `json:"-"`
	GitCommit   string `json:"-"`
	AppVersion  string `json:"-"`
	GithubURL   string `json:"-"`
}

type Message struct {
	ID        string `json:"id"`
	Body      string `json:"message"`
	Author    string `json:"author"`
	Internal  bool   `json:"-" `
	CreatedAt int64  `json:"createdAt"`
}

func (s Service) query(ctx context.Context, scope Scope) *gorm.DB {
	db := s.DB.WithContext(ctx).Table("tickets").Where("application_id = ?", scope.ApplicationID)
	if !scope.Staff || scope.CustomerID > 0 {
		db = db.Where("kind = 'customer'")
	}
	if scope.CustomerID > 0 {
		db = db.Where("customer_id = ?", scope.CustomerID)
	}
	return db
}

func (s Service) Get(ctx context.Context, scope Scope, id string) (Ticket, error) {
	var ticket Ticket
	err := s.query(ctx, scope).Where("(id = ? OR number = ?)", id, id).Take(&ticket).Error
	return ticket, err
}

func (s Service) List(ctx context.Context, scope Scope, status string, page int) ([]Ticket, error) {
	result := make([]Ticket, 0)
	db := s.query(ctx, scope)
	if status != "" {
		db = db.Where("status = ?", status)
	}
	err := db.Order("created_at DESC, id DESC").Limit(50).Offset(page * 50).Find(&result).Error
	return result, err
}

// Create enregistre le client, le compteur, le ticket et l'idempotence dans la même transaction.
func (s Service) Create(ctx context.Context, scope Scope, input Input, kind, source string, apiKeyID int64, requestKey string) (Ticket, bool, error) {
	var ticket Ticket
	raw, _ := json.Marshal(input)
	hash := security.Digest(string(raw))
	input.Subject = strings.TrimSpace(input.Subject)
	input.Message = strings.TrimSpace(input.Message)
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	if input.Category == "" {
		input.Category = "autre"
	}
	if input.Subject == "" || len(input.Subject) > 200 || input.Message == "" || len(input.Message) > 20000 ||
		len(raw) > 28000 || len(input.ExternalUserID) > 200 || len(input.Name) > 200 || len(input.Email) > 254 ||
		!categoryPattern.MatchString(input.Category) || len(requestKey) > 128 || scope.ApplicationID <= 0 {
		return ticket, false, ErrInvalid
	}
	if kind == "customer" {
		address, err := mail.ParseAddress(input.Email)
		if err != nil || address.Address != input.Email {
			return ticket, false, ErrInvalid
		}
	} else if kind != "internal" || !scope.Staff {
		return ticket, false, ErrInvalid
	}
	reused := false
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if requestKey != "" {
			var existing struct {
				RequestHash string
				TicketID    string
			}
			err := tx.Table("idempotency_keys").Where("api_key_id=? AND request_key=?", apiKeyID, requestKey).Take(&existing).Error
			if err == nil {
				if existing.RequestHash != hash {
					return ErrConflict
				}
				reused = true
				return tx.Table("tickets").Where("application_id=? AND kind='customer' AND id=?", scope.ApplicationID, existing.TicketID).Take(&ticket).Error
			}
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
		var application struct{ Prefix string }
		if err := tx.Table("applications").Where("id=? AND active=1", scope.ApplicationID).Take(&application).Error; err != nil {
			return err
		}
		var customerID *int64
		if kind == "customer" {
			var customer struct {
				ID             int64
				ExternalUserID string
			}
			if err := tx.Exec("INSERT INTO customers(application_id,email,name,external_user_id) VALUES(?,?,?,?) ON CONFLICT(application_id,email) DO NOTHING", scope.ApplicationID, input.Email, input.Name, input.ExternalUserID).Error; err != nil {
				return err
			}
			if err := tx.Table("customers").Where("application_id=? AND email=?", scope.ApplicationID, input.Email).Take(&customer).Error; err != nil {
				return err
			}
			if scope.CustomerID > 0 && scope.CustomerID != customer.ID {
				return ErrInvalid
			}
			if customer.ExternalUserID != "" && input.ExternalUserID != "" && customer.ExternalUserID != input.ExternalUserID {
				return ErrConflict
			}
			customerID = &customer.ID
		}
		var sequence int64
		if err := tx.Raw("INSERT INTO ticket_sequences(application_id,value) VALUES(?,1) ON CONFLICT(application_id) DO UPDATE SET value=value+1 RETURNING value", scope.ApplicationID).Scan(&sequence).Error; err != nil {
			return err
		}
		now := time.Now().Unix()
		ticket = Ticket{ID: security.Token(), Number: fmt.Sprintf("%s-%06d", application.Prefix, sequence), Kind: kind, Subject: input.Subject, Description: input.Message, Category: input.Category, Priority: "NORMAL", Status: "OPEN", CreatedAt: now}
		metadata := "{}"
		if input.Metadata != nil {
			encoded, _ := json.Marshal(input.Metadata)
			metadata = string(encoded)
		}
		if err := tx.Exec("INSERT INTO tickets(id,application_id,number,kind,customer_id,subject,description,source,category,priority,status,metadata,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)", ticket.ID, scope.ApplicationID, ticket.Number, kind, customerID, ticket.Subject, ticket.Description, source, ticket.Category, ticket.Priority, ticket.Status, metadata, now, now).Error; err != nil {
			return err
		}
		if err := tx.Exec("INSERT INTO audit_logs(actor,action,target,created_at) VALUES(?,?,?,?)", source, "ticket.create", ticket.ID, now).Error; err != nil {
			return err
		}
		if err := s.notifyStaff(tx, ticket, scope.ApplicationID, "Nouveau ticket client"); err != nil {
			return err
		}
		if err := s.notify(tx, ticket, "Création du ticket", "Votre ticket a été enregistré."); err != nil {
			return err
		}
		if requestKey != "" {
			return tx.Exec("INSERT INTO idempotency_keys VALUES(?,?,?,?)", apiKeyID, requestKey, hash, ticket.ID).Error
		}
		return nil
	})
	return ticket, reused, err
}

func (s Service) Messages(ctx context.Context, scope Scope, id string, page int) ([]Message, error) {
	ticket, err := s.Get(ctx, scope, id)
	if err != nil {
		return nil, err
	}
	messages := make([]Message, 0)
	db := s.DB.WithContext(ctx).Table("ticket_messages").Where("ticket_id=?", ticket.ID)
	if !scope.Staff {
		db = db.Where("internal=0")
	}
	err = db.Order("created_at, id").Limit(50).Offset(page * 50).Find(&messages).Error
	return messages, err
}

func (s Service) Reply(ctx context.Context, scope Scope, id, body string, internal bool) error {
	body = strings.TrimSpace(body)
	if body == "" || len(body) > 20000 || (internal && !scope.Staff) {
		return ErrInvalid
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ticket, err := (Service{DB: tx}).Get(ctx, scope, id)
		if err != nil {
			return err
		}
		if !scope.Staff && ticket.Status == "CLOSED" {
			return ErrConflict
		}
		author := "customer"
		if scope.Staff {
			author = "administrator"
		}
		now := time.Now().Unix()
		if err := tx.Exec("INSERT INTO ticket_messages VALUES(?,?,?,?,?,?)", security.Token(), ticket.ID, body, author, internal, now).Error; err != nil {
			return err
		}
		if err := tx.Exec("UPDATE tickets SET updated_at=?, first_reply_at=CASE WHEN ? THEN COALESCE(first_reply_at,?) ELSE first_reply_at END WHERE id=?", now, scope.Staff && !internal, now, ticket.ID).Error; err != nil {
			return err
		}
		if !scope.Staff {
			return s.notifyStaff(tx, ticket, scope.ApplicationID, "Nouvelle réponse client")
		}
		if scope.Staff && !internal {
			return s.notify(tx, ticket, "Nouvelle réponse", "Une réponse est disponible sur votre portail.")
		}
		return nil
	})
}

var transitions = map[string][]string{
	"OPEN":             {"IN_PROGRESS", "WAITING_CUSTOMER", "WAITING_INTERNAL", "RESOLVED"},
	"IN_PROGRESS":      {"WAITING_CUSTOMER", "WAITING_INTERNAL", "RESOLVED"},
	"WAITING_CUSTOMER": {"IN_PROGRESS", "WAITING_INTERNAL", "RESOLVED"},
	"WAITING_INTERNAL": {"IN_PROGRESS", "WAITING_CUSTOMER", "RESOLVED"},
	"RESOLVED":         {"CLOSED", "REOPENED"},
	"CLOSED":           {"REOPENED"},
	"REOPENED":         {"IN_PROGRESS", "WAITING_CUSTOMER", "WAITING_INTERNAL", "RESOLVED"},
}

func (s Service) Transition(ctx context.Context, scope Scope, id, status string) error {
	if !scope.Staff && status != "REOPENED" {
		return ErrInvalid
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ticket, err := (Service{DB: tx}).Get(ctx, scope, id)
		if err != nil {
			return err
		}
		return s.transition(tx, scope, ticket, status, true)
	})
}

func (s Service) transition(tx *gorm.DB, scope Scope, ticket Ticket, status string, notify bool) error {
	allowed := false
	for _, next := range transitions[ticket.Status] {
		if next == status {
			allowed = true
			break
		}
	}
	if !allowed || (ticket.Kind == "internal" && status == "WAITING_CUSTOMER") {
		return ErrConflict
	}
	now := time.Now().Unix()
	if err := tx.Exec(`UPDATE tickets SET status=?,updated_at=?,
 resolved_at=CASE WHEN ?='RESOLVED' THEN ? WHEN ?='REOPENED' THEN NULL ELSE resolved_at END,
 closed_at=CASE WHEN ?='CLOSED' THEN ? WHEN ?='REOPENED' THEN NULL ELSE closed_at END WHERE id=?`,
		status, now, status, now, status, status, now, status, ticket.ID).Error; err != nil {
		return err
	}
	if err := tx.Exec("INSERT INTO ticket_history(ticket_id,previous_status,status,changed_at) VALUES(?,?,?,?)", ticket.ID, ticket.Status, status, now).Error; err != nil {
		return err
	}
	if err := recordAction(tx, scope, "ticket.status", ticket.ID); err != nil {
		return err
	}
	notice := map[string]string{"IN_PROGRESS": "Votre ticket est en cours de traitement.", "WAITING_CUSTOMER": "Des informations complémentaires sont attendues.", "RESOLVED": "Votre ticket a été résolu.", "CLOSED": "Votre ticket a été fermé.", "REOPENED": "Votre ticket a été rouvert."}[status]
	if notice != "" && notify {
		return s.notify(tx, ticket, "Suivi du ticket", notice)
	}
	return nil
}

// notify enregistre une notification publique sans reprendre le contenu du ticket.
func (s Service) notify(tx *gorm.DB, ticket Ticket, subject, notice string) error {
	if s.SealEmail == nil || ticket.Kind != "customer" {
		return nil
	}
	var recipient struct {
		Email, Host   string
		ApplicationID int64
	}
	err := tx.Table("tickets t").Select("c.email,d.host,t.application_id").
		Joins("JOIN customers c ON c.application_id=t.application_id AND c.id=t.customer_id").
		Joins("JOIN application_domains d ON d.application_id=t.application_id AND d.is_primary=1").
		Joins("LEFT JOIN application_settings a ON a.application_id=t.application_id").
		Where("t.id=? AND COALESCE(a.notify_customer,1)=1", ticket.ID).Take(&recipient).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	body, err := s.SealEmail("Bonjour,\n\n" + notice + "\nhttps://" + recipient.Host + "/tickets/" + ticket.Number + "\n")
	if err != nil {
		return err
	}
	return tx.Exec("INSERT INTO email_outbox(id,recipient,subject,body,next_attempt,application_id,purpose) VALUES(?,?,?,?,unixepoch(),?,'ticket')", security.Token(), recipient.Email, subject+" "+ticket.Number, body, recipient.ApplicationID).Error
}

// notifyStaff limite la diffusion aux comptes autorisés pour l’application.
func (s Service) notifyStaff(tx *gorm.DB, ticket Ticket, app int64, event string) error {
	if s.SealEmail == nil || s.AdminHost == "" || ticket.Kind != "customer" {
		return nil
	}
	var recipients []string
	if err := assigneeQuery(tx, Scope{ApplicationID: app}).Order("a.id").Limit(20).Pluck("a.email", &recipients).Error; err != nil {
		return err
	}
	if len(recipients) == 0 {
		return nil
	}
	content := fmt.Sprintf("%s · %s\nhttps://%s/admin/tickets/%s?app=%d\n", event, ticket.Number, s.AdminHost, ticket.ID, app)
	body, err := s.SealEmail(content)
	if err != nil {
		return err
	}
	for _, recipient := range recipients {
		if err := tx.Exec("INSERT INTO email_outbox(id,recipient,subject,body,next_attempt,application_id,purpose) VALUES(?,?,?,?,unixepoch(),?,'staff')", security.Token(), recipient, event+" "+ticket.Number, body, app).Error; err != nil {
			return err
		}
	}
	return nil
}
