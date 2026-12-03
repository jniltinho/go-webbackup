package service

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"sort"
	"strconv"
	"strings"
	"time"

	"go-webbackup/internal/model"
)

// SMTP is the mail server of the Settings page. Password is write-only.
type SMTP struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	User        string `json:"user"`
	Password    string `json:"password,omitempty"`
	From        string `json:"from"`
	HasPassword bool   `json:"has_password"`
}

// SMTPSettings reads the mail settings (without the password unless withSecret).
func (s *Service) SMTPSettings(withSecret bool) SMTP {
	var rows []model.Setting
	s.DB.Where("key LIKE ?", "smtp.%").Find(&rows)
	out := SMTP{Port: 587}
	for _, r := range rows {
		switch r.Key {
		case "smtp.host":
			out.Host = r.Value
		case "smtp.port":
			out.Port, _ = strconv.Atoi(r.Value)
		case "smtp.user":
			out.User = r.Value
		case "smtp.from":
			out.From = r.Value
		case "smtp.password":
			out.HasPassword = len(r.Secret) > 0
			if withSecret {
				out.Password, _ = s.Box.Open(r.Secret)
			}
		}
	}
	return out
}

// SaveSMTP stores the mail settings; an empty password keeps the stored one.
func (s *Service) SaveSMTP(in SMTP) error {
	in.Host, in.User, in.From = strings.TrimSpace(in.Host), strings.TrimSpace(in.User), strings.TrimSpace(in.From)
	f := map[string]string{}
	if in.Host != "" && (in.Port < 1 || in.Port > 65535) {
		f["port"] = "1 to 65535"
	}
	if in.Host != "" && !strings.Contains(in.From, "@") {
		f["from"] = "the sender address is required"
	}
	if strings.ContainsAny(in.Host+in.User+in.From, "\r\n") {
		f["host"] = "no line breaks"
	}
	if len(f) > 0 {
		return Invalid(f)
	}
	for k, v := range map[string]string{"smtp.host": in.Host, "smtp.port": strconv.Itoa(in.Port), "smtp.user": in.User, "smtp.from": in.From} {
		if err := s.DB.Save(&model.Setting{Key: k, Value: v}).Error; err != nil {
			return err
		}
	}
	if in.Password != "" {
		return s.DB.Save(&model.Setting{Key: "smtp.password", Secret: s.Box.Seal(in.Password)}).Error
	}
	return nil
}

// SendMail sends a plain-text message through the configured server (implicit TLS on 465, STARTTLS when the
// server offers it otherwise).
func (s *Service) SendMail(to []string, subject, body string) error {
	c := s.SMTPSettings(true)
	if c.Host == "" {
		return errors.New("the mail server is not configured (Settings)")
	}
	if len(to) == 0 {
		return errors.New("no recipient")
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	msg := []byte("From: " + c.From + "\r\nTo: " + strings.Join(to, ", ") + "\r\nSubject: " + strings.NewReplacer("\r", " ", "\n", " ").Replace(subject) +
		"\r\nDate: " + time.Now().Format(time.RFC1123Z) + "\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" +
		strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\n", "\r\n"))
	var auth smtp.Auth
	if c.User != "" {
		auth = smtp.PlainAuth("", c.User, c.Password, c.Host)
	}
	err := func() error {
		if c.Port != 465 {
			return smtp.SendMail(addr, auth, c.From, to, msg)
		}
		conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 15 * time.Second}, "tcp", addr, &tls.Config{ServerName: c.Host})
		if err != nil {
			return err
		}
		cl, err := smtp.NewClient(conn, c.Host)
		if err != nil {
			return err
		}
		defer cl.Close()
		if auth != nil {
			if err := cl.Auth(auth); err != nil {
				return err
			}
		}
		if err := cl.Mail(c.From); err != nil {
			return err
		}
		for _, r := range to {
			if err := cl.Rcpt(r); err != nil {
				return err
			}
		}
		w, err := cl.Data()
		if err != nil {
			return err
		}
		if _, err := w.Write(msg); err != nil {
			return err
		}
		if err := w.Close(); err != nil {
			return err
		}
		return cl.Quit()
	}()
	if err != nil {
		return errors.New(mask(err.Error(), c.Password))
	}
	return nil
}

// NotifyRun mails the summary and log of a finished run to the job's recipients. An error asks for a retry.
func (s *Service) NotifyRun(runID uint) error {
	d, err := s.Run(runID)
	if err != nil {
		return nil
	}
	job, err := s.job(d.JobID)
	if err != nil || job.Recipients == "" {
		return nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Job:      %s\nServer:   %s\nStatus:   %s\nTrigger:  %s\nStored:   %d\nFailed:   %d\nSize:     %s\n", d.JobName, d.ServerName,
		strings.ToUpper(d.Status), d.Trigger, d.OKCount, d.FailCount, human(d.Bytes))
	if d.Error != "" {
		fmt.Fprintf(&b, "Reason:   %s\n", d.Error)
	}
	b.WriteString("\nDatabases\n")
	for _, it := range d.Items {
		fmt.Fprintf(&b, "  %-9s %s", it.Status, it.Database)
		if it.Error != "" {
			fmt.Fprintf(&b, " — %s", strings.ReplaceAll(it.Error, "\n", " | "))
		} else if it.Bytes > 0 {
			fmt.Fprintf(&b, " (%s)", human(it.Bytes))
		}
		b.WriteString("\n")
	}
	b.WriteString("\nLog\n" + d.Log)
	subject := fmt.Sprintf("[%s] %s: %s (%s)", s.Settings().AppName, strings.ToUpper(d.Status), d.JobName, d.ServerName)
	if err := s.SendMail(strings.Split(job.Recipients, ", "), subject, b.String()); err != nil {
		s.System("error", "notify.mail", d.JobName, err.Error())
		return err
	}
	s.System("info", "notify.mail", d.JobName, fmt.Sprintf("run #%d sent to %s", d.ID, job.Recipients))
	return nil
}

// Dashboard is the overview page.
type Dashboard struct {
	Servers   int64            `json:"servers"`
	Jobs      int64            `json:"jobs"`
	Storages  int64            `json:"storages"`
	Backups   int64            `json:"backups"`
	Bytes     int64            `json:"bytes"`
	Last24h   map[string]int64 `json:"last_24h"`
	Latest    []model.Run      `json:"latest"`
	Upcoming  []Upcoming       `json:"upcoming"`
	WorkerUp  bool             `json:"worker_up"`
	ServerNow time.Time        `json:"server_now"`
	Timezone  string           `json:"timezone"`
}

// Upcoming is a scheduled run to come.
type Upcoming struct {
	JobID uint      `json:"job_id"`
	Job   string    `json:"job"`
	At    time.Time `json:"at"`
}

// Dashboard computes the overview.
func (s *Service) Dashboard() Dashboard {
	d := Dashboard{Last24h: map[string]int64{}, ServerNow: time.Now(), Timezone: s.Loc.String()}
	s.DB.Model(&model.Server{}).Count(&d.Servers)
	s.DB.Model(&model.Job{}).Count(&d.Jobs)
	s.DB.Model(&model.Storage{}).Count(&d.Storages)
	s.DB.Model(&model.Backup{}).Where("status = ?", "stored").Count(&d.Backups)
	s.DB.Model(&model.Backup{}).Where("status = ?", "stored").Select("COALESCE(SUM(bytes),0)").Scan(&d.Bytes)
	var rows []struct {
		Status string
		N      int64
	}
	s.DB.Model(&model.Run{}).Select("status, COUNT(*) AS n").Where("created_at > ?", time.Now().Add(-24*time.Hour)).Group("status").Scan(&rows)
	for _, r := range rows {
		d.Last24h[r.Status] = r.N
	}
	s.DB.Omit("log").Order("id DESC").Limit(10).Find(&d.Latest)
	var jobs []model.Job
	s.DB.Where("enabled = ? AND cron <> ''", true).Find(&jobs)
	for _, j := range jobs {
		if at := s.nextRun(j.Cron); at != nil {
			d.Upcoming = append(d.Upcoming, Upcoming{j.ID, j.Name, *at})
		}
	}
	sort.Slice(d.Upcoming, func(i, k int) bool { return d.Upcoming[i].At.Before(d.Upcoming[k].At) })
	if len(d.Upcoming) > 8 {
		d.Upcoming = d.Upcoming[:8]
	}
	if s.Queue != nil {
		d.WorkerUp, _ = s.Queue.WorkerAlive()
	}
	return d
}
