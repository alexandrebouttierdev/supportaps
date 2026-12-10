package tickets

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/alexandrebouttierdev/supportaps/internal/security"
	"gorm.io/gorm"
)

type ScheduledReminder struct {
	TicketID, Number, Subject string
	ApplicationID, DueAt      int64
	DeliveredAt               *int64
}

// Reminders affiche seulement les rappels personnels encore autorisés.
func (s Service) Reminders(ctx context.Context, administratorID int64) ([]ScheduledReminder, error) {
	var result []ScheduledReminder
	err := s.DB.WithContext(ctx).Raw(`SELECT t.id AS ticket_id,t.number,t.subject,t.application_id,r.due_at,r.delivered_at
  FROM reminders r JOIN tickets t ON t.id=r.ticket_id JOIN administrators a ON a.id=r.administrator_id
  WHERE r.administrator_id=? AND (a.role IN ('super','admin') OR EXISTS (
  SELECT 1 FROM administrator_applications aa WHERE aa.administrator_id=a.id AND aa.application_id=t.application_id))
  ORDER BY (r.delivered_at IS NOT NULL),r.due_at LIMIT 50`, administratorID).Scan(&result).Error
	return result, err
}

// RunScheduled traite des lots bornés et conserve les échéances en SQLite.
func (s Service) RunScheduled(ctx context.Context, adminHost string) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if err := s.ProcessScheduled(ctx, adminHost, time.Now().UTC()); err != nil && ctx.Err() == nil {
				slog.Error("tâches planifiées en échec")
			}
			timer.Reset(time.Minute)
		}
	}
}

func (s Service) ProcessScheduled(ctx context.Context, adminHost string, now time.Time) error {
	db := s.DB.WithContext(ctx)
	var due []string
	err := db.Raw(`SELECT r.template_ticket_id FROM recurring_tasks r JOIN tickets t ON t.id=r.template_ticket_id
  JOIN applications a ON a.id=t.application_id WHERE r.active=1 AND a.active=1 AND r.next_at<=?
  ORDER BY r.next_at,r.template_ticket_id LIMIT 20`, now.Unix()).Scan(&due).Error
	if err != nil {
		return err
	}
	for _, id := range due {
		if err := s.createOccurrence(ctx, id, now); err != nil {
			return err
		}
	}
	if err := s.processReminders(ctx, adminHost, now); err != nil {
		return err
	}
	for _, table := range []string{"sessions", "portal_sessions", "magic_link_tokens"} {
		// La liste des tables est fixée ici et ne contient aucune valeur de requête.
		if err := db.Exec("DELETE FROM "+table+" WHERE expires_at<=?", now.Unix()).Error; err != nil {
			return err
		}
	}
	if err := db.Exec("DELETE FROM portal_login_limits WHERE next_allowed<=?", now.Unix()).Error; err != nil {
		return err
	}
	return db.Exec("DELETE FROM authentication_limits WHERE window_start<?", now.Unix()-7200).Error
}

func (s Service) createOccurrence(ctx context.Context, id string, now time.Time) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row struct {
			ApplicationID                                                              int64
			Subject, Description, Category, Priority, GitCommit, AppVersion, GithubURL string
			IntervalDays                                                               int
		}
		op := tx.Raw(`SELECT t.*,r.interval_days FROM recurring_tasks r JOIN tickets t ON t.id=r.template_ticket_id
   JOIN applications a ON a.id=t.application_id WHERE r.template_ticket_id=? AND r.active=1 AND a.active=1
   AND r.next_at<=? AND t.kind='internal'`, id, now.Unix()).Scan(&row)
		if op.Error != nil || op.RowsAffected == 0 {
			return op.Error
		}
		service := Service{DB: tx}
		scope := Scope{ApplicationID: row.ApplicationID, Staff: true}
		ticket, _, err := service.Create(ctx, scope, Input{Subject: row.Subject, Message: row.Description, Category: row.Category}, "internal", "recurrence", 0, "")
		if err != nil {
			return err
		}
		if err := tx.Exec("UPDATE tickets SET priority=?,git_commit=?,app_version=?,github_url=? WHERE id=?", row.Priority, row.GitCommit, row.AppVersion, row.GithubURL, ticket.ID).Error; err != nil {
			return err
		}
		return tx.Exec("UPDATE recurring_tasks SET next_at=? WHERE template_ticket_id=?", now.AddDate(0, 0, row.IntervalDays).Unix(), id).Error
	})
}

func (s Service) processReminders(ctx context.Context, adminHost string, now time.Time) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []struct {
			ID, TicketID, Number, Email string
			ApplicationID               int64
			Allowed                     bool
		}
		err := tx.Raw(`SELECT r.id,t.id AS ticket_id,t.number,t.application_id,a.email,
   (a.role IN ('super','admin') OR EXISTS (SELECT 1 FROM administrator_applications aa WHERE aa.administrator_id=a.id AND aa.application_id=t.application_id)) AS allowed
   FROM reminders r JOIN tickets t ON t.id=r.ticket_id JOIN administrators a ON a.id=r.administrator_id
   WHERE r.due_at<=? AND r.delivered_at IS NULL ORDER BY r.due_at,r.id LIMIT 30`, now.Unix()).Scan(&rows).Error
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.Allowed && s.SealEmail != nil {
				body := fmt.Sprintf("Un rappel est arrivé à échéance pour le ticket %s.\nhttps://%s/admin/tickets/%s?app=%d\n", row.Number, adminHost, row.TicketID, row.ApplicationID)
				encrypted, err := s.SealEmail(body)
				if err != nil {
					return err
				}
				if err := tx.Exec("INSERT INTO email_outbox(id,recipient,subject,body,next_attempt,application_id,purpose) VALUES(?,?,?,?,?,?,'reminder')", security.Token(), row.Email, "Rappel SupportOps "+row.Number, encrypted, now.Unix(), row.ApplicationID).Error; err != nil {
					return err
				}
			}
			if err := tx.Exec("UPDATE reminders SET delivered_at=? WHERE id=?", now.Unix(), row.ID).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
