package server

import (
	"strconv"
	"time"

	"github.com/alexandrebouttierdev/supportaps/internal/tickets"
	"github.com/gin-gonic/gin"
)

const formTimeLayout = "2006-01-02T15:04"

func (s *server) ticketWorkflow(c *gin.Context) {
	scope, ok := s.staffScope(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	id := c.Param("id")
	ticket, err := s.tickets.Get(ctx, scope, id)
	if err != nil {
		result(c, err)
		return
	}
	switch c.PostForm("action") {
	case "details":
		info := tickets.Details{Priority: c.PostForm("priority"), Category: c.PostForm("category"),
			GitCommit: c.PostForm("git_commit"), AppVersion: c.PostForm("app_version"), GithubURL: c.PostForm("github_url")}
		if assignee := c.PostForm("assigned_to"); assignee != "" {
			number, parseErr := strconv.ParseInt(assignee, 10, 64)
			if parseErr != nil || number <= 0 {
				result(c, tickets.ErrInvalid)
				return
			}
			info.AssignedTo = &number
		}
		if raw := c.PostForm("due_at"); raw != "" {
			date, parseErr := time.ParseInLocation(formTimeLayout, raw, s.config.Location)
			if parseErr != nil {
				result(c, tickets.ErrInvalid)
				return
			}
			due := date.Unix()
			info.DueAt = &due
		}
		err = s.tickets.UpdateDetails(ctx, scope, id, info)
	case "checklist":
		err = s.tickets.Checklist(ctx, scope, id, c.PostForm("item"), c.PostForm("content"), c.PostForm("completed") == "1")
	case "link", "unlink":
		err = s.tickets.Link(ctx, scope, id, c.PostForm("other"), c.PostForm("action") == "unlink")
	case "resolve-linked":
		if c.PostForm("confirm") != "1" {
			result(c, tickets.ErrInvalid)
			return
		}
		err = s.tickets.ResolveLinked(ctx, scope, id, c.PostForm("notify") == "1")
	case "reminder":
		date, parseErr := time.ParseInLocation(formTimeLayout, c.PostForm("reminder_at"), s.config.Location)
		if parseErr != nil {
			result(c, tickets.ErrInvalid)
			return
		}
		err = s.tickets.Reminder(ctx, scope, id, date)
	case "label", "unlabel":
		err = s.tickets.SetLabel(ctx, scope, id, c.PostForm("label"), c.PostForm("action") == "unlabel")
	case "recurrence":
		days, parseErr := strconv.Atoi(c.PostForm("days"))
		if parseErr != nil {
			result(c, tickets.ErrInvalid)
			return
		}
		err = s.tickets.Recurrence(ctx, scope, id, days)
	default:
		err = tickets.ErrInvalid
	}
	if err != nil {
		result(c, err)
		return
	}
	c.Redirect(303, "/admin/tickets/"+ticket.ID+"?app="+strconv.FormatInt(scope.ApplicationID, 10))
}

func (s *server) reminders(c *gin.Context) {
	values, err := s.tickets.Reminders(c.Request.Context(), currentSession(c).AdministratorID)
	if err != nil {
		result(c, err)
		return
	}
	type pageReminder struct {
		tickets.ScheduledReminder
		DisplayTime string
	}
	result := make([]pageReminder, 0, len(values))
	for _, value := range values {
		result = append(result, pageReminder{value, time.Unix(value.DueAt, 0).In(s.config.Location).Format("02/01/2006 15:04 MST")})
	}
	c.HTML(200, "reminders", withShell(c, gin.H{"Reminders": result}))
}
