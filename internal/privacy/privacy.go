// Package privacy encadre l’export et la suppression des données d’un client.
package privacy

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/alexandrebouttierdev/supportaps/internal/tickets"
	"gorm.io/gorm"
)

type Export struct {
	Email, Name, ExternalUserID string
	Tickets                     []tickets.Ticket `gorm:"-"`
	Messages                    []PublicMessage  `gorm:"-"`
	Page, MessagesPage          int
}

type PublicMessage struct {
	TicketID, ID, Body, Author string
	CreatedAt                  int64
}

type Request struct {
	ApplicationID, CustomerID, RequestedAt int64
	Application, Email                     string
}

type Service struct{ DB *gorm.DB }

// ExportPage utilise une projection publique et borne le volume d’une page.
func (s Service) ExportPage(ctx context.Context, app, customer int64, page, messagesPage int) (Export, error) {
	var result Export
	db := s.DB.WithContext(ctx)
	if err := db.Table("customers").Select("email,name,external_user_id").Where("application_id=? AND id=?", app, customer).Take(&result).Error; err != nil {
		return result, err
	}
	scope := tickets.Scope{ApplicationID: app, CustomerID: customer}
	items, err := (tickets.Service{DB: db}).List(ctx, scope, "", page)
	if err != nil {
		return result, err
	}
	result.Tickets = items
	result.Page = page
	result.MessagesPage = messagesPage
	result.Messages = []PublicMessage{}
	if len(items) == 0 {
		return result, nil
	}
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	err = db.Table("ticket_messages").Select("ticket_id,id,body,author,created_at").Where("internal=0 AND ticket_id IN (?)", ids).
		Order("created_at,id").Limit(50).Offset(messagesPage * 50).Find(&result.Messages).Error
	if err != nil {
		return result, err
	}

	return result, nil
}

func (s Service) Request(ctx context.Context, app, customer int64) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		op := tx.Exec("INSERT INTO privacy_requests VALUES(?,?,unixepoch()) ON CONFLICT DO NOTHING", app, customer)
		if op.Error != nil || op.RowsAffected == 0 {
			return op.Error
		}
		return audit(tx, "customer", "privacy.request", app, customer)
	})
}

func (s Service) Requests(ctx context.Context, page int) ([]Request, error) {
	var result []Request
	err := s.DB.WithContext(ctx).Raw(`SELECT p.*,a.name AS application,c.email FROM privacy_requests p
  JOIN applications a ON a.id=p.application_id JOIN customers c ON c.application_id=p.application_id AND c.id=p.customer_id
  ORDER BY p.requested_at,p.application_id,p.customer_id LIMIT 50 OFFSET ?`, page*50).Scan(&result).Error
	return result, err
}

func (s Service) HasRequest(ctx context.Context, app, customer int64) (bool, error) {
	var count int64
	err := s.DB.WithContext(ctx).Table("privacy_requests").Where("application_id=? AND customer_id=?", app, customer).Count(&count).Error
	return count == 1, err
}

func (s Service) RecordExport(ctx context.Context, actor string, app, customer int64) error {
	return audit(s.DB.WithContext(ctx), actor, "privacy.export", app, customer)
}

// Erase supprime les enregistrements applicatifs et programme l’effacement des fichiers privés.
func (s Service) Erase(ctx context.Context, actor string, app, customer int64) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row Request
		err := tx.Table("privacy_requests p").Select("p.*,c.email").
			Joins("JOIN customers c ON c.application_id=p.application_id AND c.id=p.customer_id").
			Where("p.application_id=? AND p.customer_id=?", app, customer).Take(&row).Error
		if err != nil {
			return err
		}
		ids := tx.Table("tickets").Select("id").Where("application_id=? AND customer_id=? AND kind='customer'", app, customer)
		if err := eraseTickets(tx, ids); err != nil {
			return err
		}
		ops := []struct {
			query string
			args  []any
		}{
			{"DELETE FROM portal_sessions WHERE application_id=? AND customer_id=?", []any{app, customer}},
			{"DELETE FROM magic_link_tokens WHERE application_id=? AND email=?", []any{app, row.Email}},
			{"DELETE FROM portal_login_limits WHERE application_id=? AND email=?", []any{app, row.Email}},
			{"DELETE FROM email_outbox WHERE application_id=? AND recipient=? AND purpose IN ('login','ticket')", []any{app, row.Email}},
			{"DELETE FROM privacy_requests WHERE application_id=? AND customer_id=?", []any{app, customer}},
			{"DELETE FROM customers WHERE application_id=? AND id=?", []any{app, customer}},
		}
		for _, op := range ops {
			if err := tx.Exec(op.query, op.args...).Error; err != nil {
				return err
			}
		}
		return audit(tx, actor, "privacy.erase", app, customer)
	})
}

func eraseTickets(tx *gorm.DB, ids *gorm.DB) error {
	// Le délai protège les lectures d’archives déjà commencées.
	if err := tx.Exec("INSERT OR IGNORE INTO attachment_garbage SELECT id,unixepoch()+86400 FROM ticket_attachments WHERE ticket_id IN (?)", ids).Error; err != nil {
		return err
	}
	for _, table := range []string{"ticket_attachments", "ticket_messages", "ticket_history", "ticket_checklist_items", "ticket_labels", "reminders", "idempotency_keys"} {
		if err := tx.Exec("DELETE FROM "+table+" WHERE ticket_id IN (?)", ids).Error; err != nil {
			return err
		}
	}
	if err := tx.Exec("DELETE FROM ticket_relations WHERE customer_ticket_id IN (?)", ids).Error; err != nil {
		return err
	}
	return tx.Exec("DELETE FROM tickets WHERE id IN (?)", ids).Error
}

func audit(tx *gorm.DB, actor, action string, app, customer int64) error {
	target := strconv.FormatInt(app, 10) + "/" + strconv.FormatInt(customer, 10)
	return tx.Exec("INSERT INTO audit_logs(actor,action,target,created_at) VALUES(?,?,?,unixepoch())", actor, action, target).Error
}

// Sweep supprime par petits lots les fichiers marqués et les anciens tickets fermés.
func (s Service) Sweep(ctx context.Context, attachments string, retention time.Duration, now time.Time) error {
	db := s.DB.WithContext(ctx)
	if retention > 0 {
		err := db.Transaction(func(tx *gorm.DB) error {
			var ids []string
			if err := tx.Table("tickets").Where("kind='customer' AND status='CLOSED' AND closed_at<?", now.Add(-retention).Unix()).
				Order("closed_at,id").Limit(25).Pluck("id", &ids).Error; err != nil {
				return err
			}
			if len(ids) == 0 {
				return nil
			}
			scope := tx.Table("tickets").Select("id").Where("id IN (?)", ids)
			if err := eraseTickets(tx, scope); err != nil {
				return err
			}
			return audit(tx, "scheduler", "privacy.retention", 0, int64(len(ids)))
		})
		if err != nil {
			return err
		}
	}
	var deleted []string
	if err := db.Table("attachment_garbage").Where("delete_after<=?", now.Unix()).Order("delete_after,id").Limit(100).Pluck("id", &deleted).Error; err != nil {
		return err
	}
	for _, id := range deleted {
		value, err := base64.RawURLEncoding.Strict().DecodeString(id)
		if err != nil || len(value) != 32 || base64.RawURLEncoding.EncodeToString(value) != id {
			return fmt.Errorf("référence de fichier à purger invalide")
		}
		err = os.Remove(filepath.Join(attachments, id))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := db.Exec("DELETE FROM attachment_garbage WHERE id=?", id).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s Service) Run(ctx context.Context, attachments string, retention time.Duration) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if err := s.Sweep(ctx, attachments, retention, time.Now()); err != nil && ctx.Err() == nil {
				slog.Error("purge de confidentialité en échec")
			}
			timer.Reset(5 * time.Minute)
		}
	}
}
