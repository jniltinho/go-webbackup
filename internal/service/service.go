// Package service holds the rules of the application: what may be saved, started, cancelled or deleted, and the
// audit of it. HTTP handlers and CLI commands only call it.
package service

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"go-webbackup/internal/config"
	"go-webbackup/internal/model"
	"go-webbackup/internal/secret"
	"go-webbackup/internal/storage"
)

// Queue is the background queue (internal/jobs); nil in commands that queue nothing.
type Queue interface {
	EnqueueRun(runID uint, timeout time.Duration) error
	EnqueueNotify(runID uint) error
	CancelRun(runID uint) error
	// RunTaskAlive tells whether a task that will still execute the run exists.
	RunTaskAlive(runID uint) (bool, error)
	WorkerAlive() (bool, error)
}

// Service is the application.
type Service struct {
	DB    *gorm.DB
	Box   *secret.Box
	Cfg   config.Config
	Queue Queue
	Loc   *time.Location
	// Proc names the process in system events and separates temporary files ("web" or "worker").
	Proc     string
	throttle throttle
	catalog  struct {
		sync.Mutex
		list []storage.Provider
	}
}

// New wires a service.
func New(db *gorm.DB, box *secret.Box, cfg config.Config, proc string) *Service {
	loc, _ := cfg.Location()
	return &Service{DB: db, Box: box, Cfg: cfg, Loc: loc, Proc: proc, throttle: throttle{hits: map[string][]time.Time{}}}
}

// Error is a refusal with an HTTP meaning.
type Error struct {
	Status int
	Title  string
	Detail string
	Errors map[string]string // field → message
}

func (e *Error) Error() string {
	if e.Detail != "" {
		return e.Detail
	}
	return e.Title
}

// Invalid is a form with field errors.
func Invalid(fields map[string]string) *Error {
	return &Error{Status: 422, Title: "Invalid data", Detail: "check the highlighted fields", Errors: fields}
}

// NotFound is a missing record.
func NotFound(what string) *Error {
	return &Error{Status: 404, Title: "Not found", Detail: what + " not found"}
}

// Conflict is a state that forbids the action.
func Conflict(detail string) *Error { return &Error{Status: 409, Title: "Conflict", Detail: detail} }

// Forbidden is an action the role does not allow.
func Forbidden(detail string) *Error { return &Error{Status: 403, Title: "Forbidden", Detail: detail} }

// Failed is an operation that was tried and did not work (a test, a download).
func Failed(detail string) *Error {
	return &Error{Status: 502, Title: "Operation failed", Detail: detail}
}

func unique(err error) bool {
	return err != nil && (errors.Is(err, gorm.ErrDuplicatedKey) || strings.Contains(err.Error(), "UNIQUE constraint"))
}

// Principal is who is acting.
type Principal struct {
	UserID   uint
	Username string
	Role     string
	IP       string
}

// Audit records what a user did. detail never carries a secret: callers pass field names, not values.
func (s *Service) Audit(p *Principal, action, target, result, detail string) {
	e := model.Event{At: time.Now(), Kind: "audit", Level: "info", Action: action, Target: target, Result: result, Detail: clip(detail, 2000)}
	if result != "ok" {
		e.Level = "warn"
	}
	if p != nil {
		e.Username, e.Role, e.IP = p.Username, p.Role, p.IP
	}
	s.DB.Create(&e)
}

// System records what the platform did by itself.
func (s *Service) System(level, action, target, detail string) {
	result := "ok"
	if level == "error" {
		result = "error"
	}
	s.DB.Create(&model.Event{At: time.Now(), Kind: "system", Level: level, Username: "system", Role: s.Proc,
		Action: action, Target: target, Result: result, Detail: clip(detail, 2000)})
}

// EventFilter selects audit or system entries.
type EventFilter struct {
	Kind, Username, Action, Result, Text string
	From, To                             time.Time
	Limit, Offset                        int
}

// Events lists entries newest first with the total for the filter.
func (s *Service) Events(f EventFilter) ([]model.Event, int64) {
	q := s.DB.Model(&model.Event{})
	if f.Kind != "" {
		q = q.Where("kind = ?", f.Kind)
	}
	if f.Username != "" {
		q = q.Where("username = ?", f.Username)
	}
	if f.Action != "" {
		q = q.Where("action LIKE ?", f.Action+"%")
	}
	if f.Result != "" {
		q = q.Where("result = ?", f.Result)
	}
	if f.Text != "" {
		like := "%" + f.Text + "%"
		q = q.Where("target LIKE ? OR detail LIKE ? OR action LIKE ? OR username LIKE ?", like, like, like, like)
	}
	if !f.From.IsZero() {
		q = q.Where("at >= ?", f.From)
	}
	if !f.To.IsZero() {
		q = q.Where("at < ?", f.To)
	}
	var total int64
	q.Count(&total)
	if f.Limit <= 0 || f.Limit > 5000 {
		f.Limit = 100
	}
	var out []model.Event
	q.Order("id DESC").Limit(f.Limit).Offset(f.Offset).Find(&out)
	return out, total
}

// PruneEvents removes entries older than the configured retention.
func (s *Service) PruneEvents() {
	if d := s.Settings().LogRetentionDays; d > 0 {
		s.DB.Where("at < ?", time.Now().AddDate(0, 0, -d)).Delete(&model.Event{})
	}
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

// mask hides secrets a tool may have echoed in a message.
func mask(text string, secrets ...string) string {
	for _, v := range secrets {
		if len(v) >= 4 {
			text = strings.ReplaceAll(text, v, "***")
		}
	}
	return text
}

func ptr[T any](v T) *T { return &v }

func oneOf(v string, allowed ...string) bool {
	for _, a := range allowed {
		if v == a {
			return true
		}
	}
	return false
}

func human(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
