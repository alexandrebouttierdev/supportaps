package tickets

import (
	"context"
	"strings"

	"gorm.io/gorm"
)

type CannedResponse struct{ Title, Body string }

func (s Service) Taxonomy(ctx context.Context, scope Scope) ([]Taxonomy, []Taxonomy, error) {
	var categories, labels []Taxonomy
	if !scope.Staff {
		return nil, nil, ErrInvalid
	}
	db := s.DB.WithContext(ctx)
	if err := db.Table("categories").Where("application_id=?", scope.ApplicationID).Order("label").Limit(100).Find(&categories).Error; err != nil {
		return nil, nil, err
	}
	err := db.Table("labels").Where("application_id=?", scope.ApplicationID).Order("label").Limit(100).Find(&labels).Error
	return categories, labels, err
}

func (s Service) SaveTaxonomy(ctx context.Context, scope Scope, kind, slug, label string) error {
	label = strings.TrimSpace(label)
	if !scope.Staff || !categoryPattern.MatchString(slug) || label == "" || len(label) > 100 {
		return ErrInvalid
	}
	query := "INSERT INTO categories VALUES(?,?,?) ON CONFLICT(application_id,slug) DO UPDATE SET label=excluded.label"
	if kind == "label" {
		query = "INSERT INTO labels VALUES(?,?,?) ON CONFLICT(application_id,slug) DO UPDATE SET label=excluded.label"
	} else if kind != "category" {
		return ErrInvalid
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("applications").Where("id=?", scope.ApplicationID).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return gorm.ErrRecordNotFound
		}
		if err := tx.Exec(query, scope.ApplicationID, slug, label).Error; err != nil {
			return err
		}
		return recordAction(tx, scope, "application.taxonomy", slug)
	})
}

func (s Service) Responses(ctx context.Context, scope Scope) ([]CannedResponse, error) {
	var rows []CannedResponse
	if !scope.Staff {
		return nil, ErrInvalid
	}
	err := s.DB.WithContext(ctx).Table("canned_responses").Where("application_id=?", scope.ApplicationID).Order("title").Limit(50).Find(&rows).Error
	return rows, err
}

func (s Service) SaveResponse(ctx context.Context, scope Scope, title, body string) error {
	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)
	if !scope.Staff || title == "" || len(title) > 100 || body == "" || len(body) > 10000 {
		return ErrInvalid
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("applications").Where("id=?", scope.ApplicationID).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return gorm.ErrRecordNotFound
		}
		if err := tx.Exec(`INSERT INTO canned_responses(application_id,title,body) VALUES(?,?,?)
    ON CONFLICT(application_id,title) DO UPDATE SET body=excluded.body`, scope.ApplicationID, title, body).Error; err != nil {
			return err
		}
		return recordAction(tx, scope, "application.response", title)
	})
}

func (s Service) Labels(ctx context.Context, scope Scope, id string) ([]Taxonomy, error) {
	var rows []Taxonomy
	if !scope.Staff {
		return nil, ErrInvalid
	}
	err := s.DB.WithContext(ctx).Table("ticket_labels tl").Select("l.slug,l.label").
		Joins("JOIN labels l ON l.application_id=tl.application_id AND l.slug=tl.slug").
		Where("tl.ticket_id=? AND tl.application_id=?", id, scope.ApplicationID).Order("l.label").Limit(50).Find(&rows).Error
	return rows, err
}

func (s Service) SetLabel(ctx context.Context, scope Scope, id, slug string, remove bool) error {
	if !scope.Staff || !categoryPattern.MatchString(slug) {
		return ErrInvalid
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ticket, err := (Service{DB: tx}).Get(ctx, scope, id)
		if err != nil {
			return err
		}
		if remove {
			return tx.Exec("DELETE FROM ticket_labels WHERE ticket_id=? AND application_id=? AND slug=?", ticket.ID, scope.ApplicationID, slug).Error
		}
		var count int64
		if err := tx.Table("labels").Where("application_id=? AND slug=?", scope.ApplicationID, slug).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return gorm.ErrRecordNotFound
		}
		return tx.Exec("INSERT INTO ticket_labels VALUES(?,?,?) ON CONFLICT DO NOTHING", ticket.ID, scope.ApplicationID, slug).Error
	})
}
