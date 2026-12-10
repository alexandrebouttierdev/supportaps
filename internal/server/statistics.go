package server

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/alexandrebouttierdev/supportaps/internal/tickets"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type ticketFilters struct {
	App, Status, Kind, Priority, Category, Query, Assignee, From, Until, Sort string
}

type ticketSummary struct {
	Total, Open, InProgress, Waiting, Resolved, Closed, Critical, Late, Internal int64
	CurrentMonth, PreviousMonth                                                  int64
	FirstReplySeconds, ResolutionSeconds                                         *float64
}

func (s *server) filterTickets(c *gin.Context, db *gorm.DB) (*gorm.DB, ticketFilters, error) {
	f := ticketFilters{App: c.Query("app"), Status: c.Query("status"), Kind: c.Query("kind"), Priority: c.Query("priority"), Category: c.Query("category"),
		Query: strings.TrimSpace(c.Query("q")), Assignee: c.Query("assignee"), From: c.Query("from"), Until: c.Query("until"), Sort: c.Query("sort")}
	for _, filter := range []struct{ field, value string }{{"application_id", f.App}, {"assigned_to", f.Assignee}} {
		if filter.value != "" {
			id, err := strconv.ParseInt(filter.value, 10, 64)
			if err != nil || id <= 0 {
				return db, f, tickets.ErrInvalid
			}
			db = db.Where(filter.field+"=?", id)
		}
	}
	for _, filter := range []struct{ field, value string }{{"status", f.Status}, {"kind", f.Kind}, {"priority", f.Priority}, {"category", f.Category}} {
		if len(filter.value) > 40 {
			return db, f, tickets.ErrInvalid
		}
		if filter.value != "" {
			db = db.Where(filter.field+"=?", filter.value)
		}
	}
	if len(f.Query) > 100 {
		return db, f, tickets.ErrInvalid
	}
	if f.Query != "" {
		term := "%" + strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_").Replace(f.Query) + "%"
		db = db.Where("(subject LIKE ? ESCAPE '\\' OR number LIKE ? ESCAPE '\\')", term, term)
	}
	for _, filter := range []struct {
		expression, value string
		nextDay           bool
	}{{"created_at>=?", f.From, false}, {"created_at<?", f.Until, true}} {
		if filter.value == "" {
			continue
		}
		date, err := time.ParseInLocation(time.DateOnly, filter.value, s.config.Location)
		if err != nil {
			return db, f, tickets.ErrInvalid
		}
		if filter.nextDay {
			date = date.AddDate(0, 0, 1)
		}
		db = db.Where(filter.expression, date.Unix())
	}
	return db, f, nil
}

func (s *server) summary(db *gorm.DB) (ticketSummary, error) {
	var stats ticketSummary
	now := time.Now().In(s.config.Location)
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	err := db.Session(&gorm.Session{}).Select(`COUNT(*) AS total,
  COUNT(CASE WHEN status='OPEN' THEN 1 END) AS open,
  COUNT(CASE WHEN status='IN_PROGRESS' THEN 1 END) AS in_progress,
  COUNT(CASE WHEN status IN ('WAITING_CUSTOMER','WAITING_INTERNAL') THEN 1 END) AS waiting,
  COUNT(CASE WHEN status='RESOLVED' THEN 1 END) AS resolved,
  COUNT(CASE WHEN status='CLOSED' THEN 1 END) AS closed,
  COUNT(CASE WHEN priority='CRITICAL' THEN 1 END) AS critical,
  COUNT(CASE WHEN due_at<? AND status NOT IN ('RESOLVED','CLOSED') THEN 1 END) AS late,
  COUNT(CASE WHEN kind='internal' AND status NOT IN ('RESOLVED','CLOSED') THEN 1 END) AS internal,
  COUNT(CASE WHEN created_at>=? THEN 1 END) AS current_month,
  COUNT(CASE WHEN created_at>=? AND created_at<? THEN 1 END) AS previous_month,
  AVG(first_reply_at-created_at) AS first_reply_seconds,
  AVG(resolved_at-created_at) AS resolution_seconds`, now.Unix(), month.Unix(), month.AddDate(0, -1, 0).Unix(), month.Unix()).Scan(&stats).Error
	return stats, err
}

func averageHours(value *float64) string {
	if value == nil {
		return "—"
	}
	return fmt.Sprintf("%.1f h", *value/3600)
}

func (s *server) batchTickets(c *gin.Context) {
	scope, ok := s.staffScope(c)
	if !ok {
		return
	}
	ids := c.PostFormArray("ticket")
	if c.PostForm("confirm") != "1" || len(ids) == 0 || len(ids) > 20 {
		result(c, tickets.ErrInvalid)
		return
	}
	if err := s.tickets.BatchTransition(c.Request.Context(), scope, ids, c.PostForm("status")); err != nil {
		result(c, err)
		return
	}
	c.Redirect(303, "/admin?app="+strconv.FormatInt(scope.ApplicationID, 10))
}
