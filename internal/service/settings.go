package service

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"go-webbackup/internal/model"
)

// Settings are what an administrator changes from the console. The four numbers start from config.toml (or the
// GO_WEBBACKUP_* variables); once saved here, the stored value is the one used.
type Settings struct {
	AppName string `json:"app_name"`
	// AppTitle is the headline of the sign-in page; empty shows the console's own, translated.
	AppTitle         string `json:"app_title"`
	SessionHours     int    `json:"session_hours"`
	RunTimeoutHours  int    `json:"run_timeout_hours"`
	LogRetentionDays int    `json:"log_retention_days"`
	S3ChunkMB        int    `json:"s3_chunk_mb"`
}

// Settings reads the stored settings over their defaults. It is read where it is used, not kept: the console and
// the worker are separate processes and a change must reach both.
func (s *Service) Settings() Settings {
	out := Settings{AppName: "go-webbackup", SessionHours: s.Cfg.SessionHours, RunTimeoutHours: s.Cfg.RunTimeoutHours,
		LogRetentionDays: s.Cfg.LogRetentionDays, S3ChunkMB: s.Cfg.S3ChunkMB}
	var rows []model.Setting
	s.DB.Where("key LIKE ?", "app.%").Find(&rows)
	for _, r := range rows {
		n, _ := strconv.Atoi(r.Value)
		switch r.Key {
		case "app.name":
			out.AppName = r.Value
		case "app.title":
			out.AppTitle = r.Value
		case "app.session_hours":
			out.SessionHours = n
		case "app.run_timeout_hours":
			out.RunTimeoutHours = n
		case "app.log_retention_days":
			out.LogRetentionDays = n
		case "app.s3_chunk_mb":
			out.S3ChunkMB = n
		}
	}
	return out
}

// SaveSettings validates and stores the settings.
func (s *Service) SaveSettings(in Settings) error {
	in.AppName, in.AppTitle = strings.TrimSpace(in.AppName), strings.TrimSpace(in.AppTitle)
	f := map[string]string{}
	// the name goes into page titles and mail subjects: one short line of printable text
	line := func(field, v string, max int) {
		switch {
		case strings.ContainsFunc(v, unicode.IsControl):
			f[field] = "no line breaks"
		case utf8.RuneCountInString(v) > max:
			f[field] = "at most " + strconv.Itoa(max) + " characters"
		}
	}
	if in.AppName == "" {
		f["app_name"] = "required"
	}
	line("app_name", in.AppName, 40)
	line("app_title", in.AppTitle, 80)
	between := func(field string, v, lo, hi int) {
		if v < lo || v > hi {
			f[field] = strconv.Itoa(lo) + " to " + strconv.Itoa(hi)
		}
	}
	between("session_hours", in.SessionHours, 1, 720)
	between("run_timeout_hours", in.RunTimeoutHours, 1, 720)
	between("log_retention_days", in.LogRetentionDays, 0, 3650)
	between("s3_chunk_mb", in.S3ChunkMB, 5, 5120)
	if len(f) > 0 {
		return Invalid(f)
	}
	for k, v := range map[string]string{"app.name": in.AppName, "app.title": in.AppTitle,
		"app.session_hours": strconv.Itoa(in.SessionHours), "app.run_timeout_hours": strconv.Itoa(in.RunTimeoutHours),
		"app.log_retention_days": strconv.Itoa(in.LogRetentionDays), "app.s3_chunk_mb": strconv.Itoa(in.S3ChunkMB)} {
		if err := s.DB.Save(&model.Setting{Key: k, Value: v}).Error; err != nil {
			return err
		}
	}
	return nil
}
