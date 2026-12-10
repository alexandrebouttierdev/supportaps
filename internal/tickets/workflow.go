package tickets

import (
	"context"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/alexandrebouttierdev/supportaps/internal/security"
	"gorm.io/gorm"
)

type Details struct {
	AssignedTo, DueAt                                    *int64
	Priority, Category, GitCommit, AppVersion, GithubURL string
}

type Assignee struct {
	ID    int64
	Email string
}

type ChecklistItem struct {
	ID, Content string
	Completed   bool
}

type HistoryItem struct {
	PreviousStatus, Status string
	ChangedAt              int64
}

type Taxonomy struct{ Slug, Label string }

var commitPattern = regexp.MustCompile(`^[a-fA-F0-9]{7,64}$`)

func (s Service) Assignees(ctx context.Context, scope Scope) ([]Assignee, error) {
	var result []Assignee
	if !scope.Staff {
		return nil, ErrInvalid
	}
	err := assigneeQuery(s.DB.WithContext(ctx), scope).Order("a.email").Limit(100).Find(&result).Error
	return result, err
}

func assigneeQuery(db *gorm.DB, scope Scope) *gorm.DB {
	return db.Table("administrators a").Select("a.id,a.email").
		Where("(a.role IN ('super','admin') OR (a.role='agent' AND EXISTS (SELECT 1 FROM administrator_applications aa WHERE aa.administrator_id=a.id AND aa.application_id=?)))", scope.ApplicationID)
}

func (s Service) UpdateDetails(ctx context.Context, scope Scope, id string, details Details) error {
	switch details.Priority {
	case "LOW", "NORMAL", "HIGH", "CRITICAL":
	default:
		return ErrInvalid
	}
	if !scope.Staff || !categoryPattern.MatchString(details.Category) || len(details.AppVersion) > 100 || len(details.GithubURL) > 500 ||
		(details.GitCommit != "" && !commitPattern.MatchString(details.GitCommit)) {
		return ErrInvalid
	}
	if details.GithubURL != "" {
		u, err := url.Parse(details.GithubURL)
		if err != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil || u.Path == "" {
			return ErrInvalid
		}
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ticket, err := (Service{DB: tx}).Get(ctx, scope, id)
		if err != nil {
			return err
		}
		if details.AssignedTo != nil {
			var assignee Assignee
			if err := assigneeQuery(tx, scope).Where("a.id=?", *details.AssignedTo).Take(&assignee).Error; err != nil {
				return err
			}
		}
		if ticket.Kind != "internal" && (details.GitCommit != "" || details.AppVersion != "" || details.GithubURL != "") {
			return ErrInvalid
		}
		if err := tx.Exec(`UPDATE tickets SET priority=?,category=?,assigned_to=?,due_at=?,git_commit=?,app_version=?,github_url=?,updated_at=unixepoch() WHERE id=?`,
			details.Priority, details.Category, details.AssignedTo, details.DueAt, details.GitCommit, details.AppVersion, details.GithubURL, ticket.ID).Error; err != nil {
			return err
		}
		return recordAction(tx, scope, "ticket.details", ticket.ID)
	})
}

func recordAction(tx *gorm.DB, scope Scope, action, id string) error {
	actor := "customer"
	if scope.Staff {
		actor = strconv.FormatInt(scope.ActorID, 10)
	}
	return tx.Exec("INSERT INTO audit_logs(actor,action,target,created_at) VALUES(?,?,?,unixepoch())", actor, action, id).Error
}

func (s Service) Workflow(ctx context.Context, scope Scope, id string) ([]ChecklistItem, []HistoryItem, []Ticket, error) {
	if !scope.Staff {
		return nil, nil, nil, ErrInvalid
	}
	ticket, err := s.Get(ctx, scope, id)
	if err != nil {
		return nil, nil, nil, err
	}
	db := s.DB.WithContext(ctx)
	var list []ChecklistItem
	var history []HistoryItem
	var linked []Ticket
	if err := db.Table("ticket_checklist_items").Where("ticket_id=?", ticket.ID).Order("created_at,id").Limit(50).Find(&list).Error; err != nil {
		return nil, nil, nil, err
	}
	if err := db.Table("ticket_history").Where("ticket_id=?", ticket.ID).Order("id DESC").Limit(50).Find(&history).Error; err != nil {
		return nil, nil, nil, err
	}
	err = db.Table("tickets t").Select("t.*").Joins("JOIN ticket_relations r ON (r.customer_ticket_id=t.id AND r.internal_ticket_id=?) OR (r.internal_ticket_id=t.id AND r.customer_ticket_id=?)", ticket.ID, ticket.ID).
		Where("t.application_id=?", scope.ApplicationID).Order("t.created_at DESC,t.id").Limit(50).Find(&linked).Error
	return list, history, linked, err
}

func (s Service) Checklist(ctx context.Context, scope Scope, id, item, content string, completed bool) error {
	content = strings.TrimSpace(content)
	if !scope.Staff || (item == "" && (content == "" || len(content) > 250)) {
		return ErrInvalid
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ticket, err := (Service{DB: tx}).Get(ctx, scope, id)
		if err != nil {
			return err
		}
		if ticket.Kind != "internal" {
			return ErrInvalid
		}
		if item != "" {
			op := tx.Exec("UPDATE ticket_checklist_items SET completed=? WHERE ticket_id=? AND id=?", completed, ticket.ID, item)
			if op.Error != nil {
				return op.Error
			}
			if op.RowsAffected == 0 {
				return gorm.ErrRecordNotFound
			}
		} else {
			var count int64
			if err := tx.Table("ticket_checklist_items").Where("ticket_id=?", ticket.ID).Count(&count).Error; err != nil {
				return err
			}
			if count >= 50 {
				return ErrConflict
			}
			if err := tx.Exec("INSERT INTO ticket_checklist_items VALUES(?,?,?,0,unixepoch())", security.Token(), ticket.ID, content).Error; err != nil {
				return err
			}
		}
		return recordAction(tx, scope, "ticket.checklist", ticket.ID)
	})
}

func (s Service) Link(ctx context.Context, scope Scope, id, other string, unlink bool) error {
	if !scope.Staff || other == "" {
		return ErrInvalid
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		service := Service{DB: tx}
		first, err := service.Get(ctx, scope, id)
		if err != nil {
			return err
		}
		second, err := service.Get(ctx, scope, other)
		if err != nil {
			return err
		}
		if first.Kind == "customer" {
			first, second = second, first
		}
		if first.Kind != "internal" || second.Kind != "customer" {
			return ErrInvalid
		}
		if unlink {
			if err := tx.Exec("DELETE FROM ticket_relations WHERE internal_ticket_id=? AND customer_ticket_id=?", first.ID, second.ID).Error; err != nil {
				return err
			}
		} else {
			op := tx.Exec("INSERT INTO ticket_relations VALUES(?,?) ON CONFLICT DO NOTHING", first.ID, second.ID)
			if op.Error != nil {
				return op.Error
			}
			if op.RowsAffected == 0 {
				return ErrConflict
			}
		}
		return recordAction(tx, scope, "ticket.relation", first.ID)
	})
}

// ResolveLinked applique un lot borné et atomique après résolution du ticket interne.
func (s Service) ResolveLinked(ctx context.Context, scope Scope, id string, notify bool) error {
	if !scope.Staff {
		return ErrInvalid
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ticket, err := (Service{DB: tx}).Get(ctx, scope, id)
		if err != nil {
			return err
		}
		if ticket.Kind != "internal" || (ticket.Status != "RESOLVED" && ticket.Status != "CLOSED") {
			return ErrConflict
		}
		var related []Ticket
		err = tx.Table("tickets t").Select("t.*").Joins("JOIN ticket_relations r ON r.customer_ticket_id=t.id").Where("r.internal_ticket_id=? AND t.application_id=? AND t.kind='customer' AND t.status NOT IN ('RESOLVED','CLOSED')", ticket.ID, scope.ApplicationID).Order("t.id").Limit(100).Find(&related).Error
		if err != nil {
			return err
		}
		for _, customer := range related {
			if err := s.transition(tx, scope, customer, "RESOLVED", notify); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s Service) Reminder(ctx context.Context, scope Scope, id string, due time.Time) error {
	if !scope.Staff || scope.ActorID == 0 || !due.After(time.Now()) {
		return ErrInvalid
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ticket, err := (Service{DB: tx}).Get(ctx, scope, id)
		if err != nil {
			return err
		}
		var count int64
		if err := tx.Table("reminders").Where("administrator_id=? AND delivered_at IS NULL", scope.ActorID).Count(&count).Error; err != nil {
			return err
		}
		if count >= 100 {
			return ErrConflict
		}
		return tx.Exec("INSERT INTO reminders(id,ticket_id,administrator_id,due_at) VALUES(?,?,?,?)", security.Token(), ticket.ID, scope.ActorID, due.Unix()).Error
	})
}

func (s Service) Recurrence(ctx context.Context, scope Scope, id string, days int) error {
	if !scope.Staff || days < 0 || days > 365 {
		return ErrInvalid
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ticket, err := (Service{DB: tx}).Get(ctx, scope, id)
		if err != nil {
			return err
		}
		if ticket.Kind != "internal" {
			return ErrInvalid
		}
		if days == 0 {
			return tx.Exec("DELETE FROM recurring_tasks WHERE template_ticket_id=?", ticket.ID).Error
		}
		return tx.Exec(`INSERT INTO recurring_tasks(template_ticket_id,interval_days,next_at) VALUES(?,?,?)
   ON CONFLICT(template_ticket_id) DO UPDATE SET interval_days=excluded.interval_days,next_at=excluded.next_at,active=1`,
			ticket.ID, days, time.Now().UTC().AddDate(0, 0, days).Unix()).Error
	})
}

// BatchTransition rejette le lot entier dès qu’un ticket échappe au périmètre ou à une transition.
func (s Service) BatchTransition(ctx context.Context, scope Scope, ids []string, status string) error {
	if !scope.Staff || len(ids) == 0 || len(ids) > 20 {
		return ErrInvalid
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		seen := make(map[string]bool, len(ids))
		for _, id := range ids {
			ticket, err := (Service{DB: tx}).Get(ctx, scope, id)
			if err != nil {
				return err
			}
			if seen[ticket.ID] {
				continue
			}
			seen[ticket.ID] = true
			if err := s.transition(tx, scope, ticket, status, true); err != nil {
				return err
			}
		}
		return nil
	})
}
