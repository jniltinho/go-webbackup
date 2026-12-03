package server

import (
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"go-webbackup/internal/model"
	"go-webbackup/internal/service"
)

// routes is the whole API: every route with the permission it needs and the action name it is audited under.
func (srv *Server) routes() {
	s := srv.S

	srv.add("GET", "/health", permNone, "health", srv.health)
	srv.add("POST", "/auth/login", permNone, "auth.login", srv.login) // audited by the service: there is no session yet
	srv.add("POST", "/auth/logout", permSelf, "auth.logout", func(c *echo.Context) error {
		s.Logout(c.Get("token").(string))
		srv.cookie(c, "", -1)
		return c.NoContent(http.StatusNoContent)
	})
	srv.add("GET", "/auth/me", permSelf, "auth.me", func(c *echo.Context) error { return c.JSON(200, srv.me(c.Get("user").(*model.User))) })
	srv.add("POST", "/auth/password", permSelf, "auth.password", func(c *echo.Context) error {
		var in struct{ Current, Password string }
		if err := c.Bind(&in); err != nil {
			return err
		}
		return noContent(c, s.ChangePassword(principal(c).UserID, in.Current, in.Password, c.Get("token").(string)))
	})

	srv.add("GET", "/dashboard", permActivity, "dashboard.read", func(c *echo.Context) error { return c.JSON(200, s.Dashboard()) })

	// servers
	srv.add("GET", "/servers", permConfig, "server.list", func(c *echo.Context) error { return c.JSON(200, s.Servers()) })
	saveServer := func(c *echo.Context) error {
		var in service.ServerInput
		if err := c.Bind(&in); err != nil {
			return err
		}
		target(c, in.Name)
		detail(c, secretsSet(map[string]string{"db_password": in.DBPassword, "ssh_password": in.SSHPassword, "ssh_key": in.SSHKey, "ssh_passphrase": in.SSHPassphrase}))
		v, err := s.SaveServer(id(c), in)
		return reply(c, v, err)
	}
	srv.add("POST", "/servers", permManage, "server.create", saveServer)
	srv.add("PUT", "/servers/:id", permManage, "server.update", saveServer)
	srv.add("DELETE", "/servers/:id", permManage, "server.delete", func(c *echo.Context) error {
		m, err := s.DeleteServer(id(c))
		if m != nil {
			target(c, m.Name)
		}
		return noContent(c, err)
	})
	srv.add("POST", "/servers/:id/test", permOperate, "server.test", func(c *echo.Context) error {
		m, res, err := s.TestServer(c.Request().Context(), id(c))
		if m != nil {
			target(c, m.Name)
		}
		if res != nil && res.HostKeyNew {
			detail(c, "SSH host key recorded: "+res.SSHFingerprint)
		}
		return reply(c, res, err)
	})
	srv.add("POST", "/servers/:id/reset-hostkey", permManage, "server.reset-hostkey", func(c *echo.Context) error {
		m, err := s.ResetHostKey(id(c))
		if m != nil {
			target(c, m.Name)
		}
		return noContent(c, err)
	})
	srv.add("GET", "/servers/:id/databases", permOperate, "server.databases", func(c *echo.Context) error {
		_, dbs, err := s.ListDatabases(c.Request().Context(), id(c))
		return reply(c, dbs, err)
	})

	// destinations
	srv.add("GET", "/storages", permConfig, "storage.list", func(c *echo.Context) error { return c.JSON(200, s.Storages()) })
	saveStorage := func(c *echo.Context) error {
		var in service.StorageInput
		if err := c.Bind(&in); err != nil {
			return err
		}
		target(c, in.Name)
		detail(c, secretsSet(map[string]string{"secret_key": in.SecretKey, "rclone_config": in.RcloneConfig}))
		v, err := s.SaveStorage(id(c), in)
		return reply(c, v, err)
	}
	srv.add("GET", "/storages/providers", permManage, "storage.providers", func(c *echo.Context) error {
		list, err := s.ProviderForms()
		return reply(c, list, err)
	})
	srv.add("POST", "/storages", permManage, "storage.create", saveStorage)
	srv.add("PUT", "/storages/:id", permManage, "storage.update", saveStorage)
	srv.add("DELETE", "/storages/:id", permManage, "storage.delete", func(c *echo.Context) error {
		m, err := s.DeleteStorage(id(c))
		if m != nil {
			target(c, m.Name)
		}
		return noContent(c, err)
	})
	srv.add("POST", "/storages/:id/test", permOperate, "storage.test", func(c *echo.Context) error {
		m, err := s.TestStorage(c.Request().Context(), id(c))
		if m != nil {
			target(c, m.Name)
		}
		return noContent(c, err)
	})

	// jobs and runs
	srv.add("GET", "/jobs", permConfig, "job.list", func(c *echo.Context) error { return c.JSON(200, s.Jobs()) })
	saveJob := func(c *echo.Context) error {
		var in service.JobInput
		if err := c.Bind(&in); err != nil {
			return err
		}
		target(c, in.Name)
		v, err := s.SaveJob(id(c), in)
		return reply(c, v, err)
	}
	srv.add("POST", "/jobs", permManage, "job.create", saveJob)
	srv.add("PUT", "/jobs/:id", permManage, "job.update", saveJob)
	srv.add("DELETE", "/jobs/:id", permManage, "job.delete", func(c *echo.Context) error {
		j, err := s.DeleteJob(id(c))
		if j != nil {
			target(c, j.Name)
		}
		return noContent(c, err)
	})
	srv.add("POST", "/jobs/:id/run", permOperate, "job.run", func(c *echo.Context) error {
		run, err := s.StartRun(id(c), "manual", principal(c).Username)
		if run != nil {
			target(c, run.JobName)
			detail(c, fmt.Sprintf("run #%d", run.ID))
		}
		return reply(c, run, err)
	})
	srv.add("GET", "/runs", permActivity, "run.list", func(c *echo.Context) error {
		items, total := s.Runs(service.RunFilter{JobID: uint(qint(c, "job_id")), Status: c.QueryParam("status"), Limit: qint(c, "limit"), Offset: qint(c, "offset")})
		return c.JSON(200, page{items, total})
	})
	srv.add("GET", "/runs/:id", permActivity, "run.read", func(c *echo.Context) error {
		d, err := s.Run(id(c))
		return reply(c, d, err)
	})
	srv.add("POST", "/runs/:id/cancel", permOperate, "run.cancel", func(c *echo.Context) error {
		run, err := s.CancelRun(id(c))
		if run != nil {
			target(c, fmt.Sprintf("%s run #%d", run.JobName, run.ID))
		}
		return noContent(c, err)
	})

	// catalog
	srv.add("GET", "/backups", permActivity, "backup.list", func(c *echo.Context) error {
		items, total := s.Backups(service.BackupFilter{Server: c.QueryParam("server"), Database: c.QueryParam("database"), Status: c.QueryParam("status"),
			JobID: uint(qint(c, "job_id")), Limit: qint(c, "limit"), Offset: qint(c, "offset")})
		return c.JSON(200, page{items, total})
	})
	srv.audited("GET", "/backups/:id/download", permOperate, "backup.download", func(c *echo.Context) error {
		b, r, err := s.OpenBackup(c.Request().Context(), id(c))
		if b != nil {
			target(c, b.Path)
		}
		if err != nil {
			return err
		}
		defer r.Close()
		h := c.Response().Header()
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", path.Base(b.Path)))
		h.Set("Content-Length", fmt.Sprint(b.Bytes))
		c.Response().WriteHeader(http.StatusOK)
		_, err = io.Copy(c.Response(), r) // straight from the destination to the browser
		return err
	})
	srv.add("DELETE", "/backups/:id", permManage, "backup.delete", func(c *echo.Context) error {
		b, err := s.DeleteBackup(c.Request().Context(), id(c))
		if b != nil {
			target(c, b.Path)
		}
		return noContent(c, err)
	})

	// users
	srv.add("GET", "/users", permAdmin, "user.list", func(c *echo.Context) error { return c.JSON(200, s.Users()) })
	saveUser := func(c *echo.Context) error {
		var in service.UserInput
		if err := c.Bind(&in); err != nil {
			return err
		}
		target(c, in.Username)
		detail(c, "role "+in.Role+secretsSet(map[string]string{"password": in.Password}))
		u, err := s.SaveUser(id(c), in)
		return reply(c, u, err)
	}
	srv.add("POST", "/users", permAdmin, "user.create", saveUser)
	srv.add("PUT", "/users/:id", permAdmin, "user.update", saveUser)
	srv.add("DELETE", "/users/:id", permAdmin, "user.delete", func(c *echo.Context) error {
		u, err := s.DeleteUser(principal(c).UserID, id(c))
		if u != nil {
			target(c, u.Username)
		}
		return noContent(c, err)
	})

	// audit trail and system log: read only, by design
	srv.add("GET", "/events", permAudit, "audit.read", func(c *echo.Context) error {
		items, total := s.Events(eventFilter(c))
		return c.JSON(200, page{items, total})
	})
	srv.audited("GET", "/events.csv", permAudit, "audit.export", func(c *echo.Context) error {
		f := eventFilter(c)
		f.Limit, f.Offset = 5000, 0
		items, _ := s.Events(f)
		h := c.Response().Header()
		h.Set("Content-Type", "text/csv; charset=utf-8")
		h.Set("Content-Disposition", `attachment; filename="webbackup-`+f.Kind+`-log.csv"`)
		w := csv.NewWriter(c.Response())
		_ = w.Write([]string{"time", "kind", "level", "user", "role", "address", "action", "target", "result", "detail"})
		for _, e := range items {
			_ = w.Write([]string{e.At.Format(time.RFC3339), e.Kind, e.Level, cell(e.Username), e.Role, e.IP, cell(e.Action), cell(e.Target), e.Result, cell(e.Detail)})
		}
		w.Flush()
		return w.Error()
	})

	// settings: what the console changes, and beside it what only config.toml or the environment sets
	srv.add("GET", "/settings", permAdmin, "settings.read", func(c *echo.Context) error {
		cfg := s.Cfg
		return c.JSON(200, map[string]any{"settings": s.Settings(), "platform": map[string]any{
			"version": Version, "timezone": s.Loc.String(), "addr": cfg.Addr, "data_dir": cfg.DataDir, "tls_mode": cfg.TLSMode,
			"secure_cookie": cfg.SecureCookie, "worker_concurrency": cfg.WorkerConcurrency, "redis_addr": cfg.RedisAddr}})
	})
	srv.add("PUT", "/settings", permAdmin, "settings.save", func(c *echo.Context) error {
		var in service.Settings
		if err := c.Bind(&in); err != nil {
			return err
		}
		target(c, in.AppName)
		return noContent(c, s.SaveSettings(in))
	})
	srv.add("GET", "/settings/smtp", permAdmin, "settings.read", func(c *echo.Context) error { return c.JSON(200, s.SMTPSettings(false)) })
	srv.add("PUT", "/settings/smtp", permAdmin, "settings.smtp", func(c *echo.Context) error {
		var in service.SMTP
		if err := c.Bind(&in); err != nil {
			return err
		}
		target(c, in.Host)
		detail(c, secretsSet(map[string]string{"password": in.Password}))
		return noContent(c, s.SaveSMTP(in))
	})
	srv.add("POST", "/settings/smtp/test", permAdmin, "settings.smtp-test", func(c *echo.Context) error {
		var in struct{ To string }
		if err := c.Bind(&in); err != nil {
			return err
		}
		target(c, in.To)
		name := s.Settings().AppName
		if err := s.SendMail([]string{strings.TrimSpace(in.To)}, "["+name+"] test message", "The mail settings of "+name+" work.\n"); err != nil {
			return service.Failed(err.Error())
		}
		return c.NoContent(http.StatusNoContent)
	})
}

// cell keeps a spreadsheet from evaluating text an attacker chose (a username tried at sign-in, an error message).
func cell(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

// secretsSet says which secrets a form carried, by name only.
func secretsSet(m map[string]string) string {
	var set []string
	for _, k := range []string{"db_password", "ssh_password", "ssh_key", "ssh_passphrase", "secret_key", "rclone_config", "password"} {
		if m[k] != "" {
			set = append(set, k)
		}
	}
	if len(set) == 0 {
		return ""
	}
	return " secrets set: " + strings.Join(set, ", ")
}

func eventFilter(c *echo.Context) service.EventFilter {
	f := service.EventFilter{Kind: c.QueryParam("kind"), Username: c.QueryParam("username"), Action: c.QueryParam("action"),
		Result: c.QueryParam("result"), Text: c.QueryParam("q"), Limit: qint(c, "limit"), Offset: qint(c, "offset")}
	if f.Kind == "" {
		f.Kind = "audit"
	}
	if t, err := time.ParseInLocation("2006-01-02", c.QueryParam("from"), srvLoc(c)); err == nil {
		f.From = t
	}
	if t, err := time.ParseInLocation("2006-01-02", c.QueryParam("to"), srvLoc(c)); err == nil {
		f.To = t.AddDate(0, 0, 1)
	}
	return f
}

func srvLoc(*echo.Context) *time.Location { return time.Local }

func reply(c *echo.Context, v any, err error) error {
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, v)
}

func noContent(c *echo.Context, err error) error {
	if err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

func (srv *Server) cookie(c *echo.Context, value string, maxAge int) {
	c.SetCookie(&http.Cookie{Name: cookieName, Value: value, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: srv.Cfg.SecureCookie, MaxAge: maxAge})
}

type meView struct {
	ID       uint     `json:"id"`
	Username string   `json:"username"`
	FullName string   `json:"full_name"`
	Role     string   `json:"role"`
	Perms    []string `json:"perms"`
	Version  string   `json:"version"`
	Timezone string   `json:"timezone"`
}

func (srv *Server) me(u *model.User) meView {
	return meView{u.ID, u.Username, u.FullName, u.Role, rolePerms[u.Role], Version, srv.S.Loc.String()}
}

func (srv *Server) login(c *echo.Context) error {
	var in struct{ Username, Password string }
	if err := c.Bind(&in); err != nil {
		return err
	}
	token, u, err := srv.S.Login(in.Username, in.Password, clientIP(c.Request()))
	if err != nil {
		return err
	}
	srv.cookie(c, token, 0) // a session cookie; the server side expires it when idle
	return c.JSON(http.StatusOK, srv.me(u))
}

// health is healthy only with the database readable, Redis reachable and a worker connected.
func (srv *Server) health(c *echo.Context) error {
	app := srv.S.Settings() // the sign-in page shows the console's name before anyone signs in
	cause := ""
	if db, err := srv.S.DB.DB(); err != nil || db.Ping() != nil {
		cause = "database"
	} else if srv.S.Queue == nil {
		cause = "queue"
	} else if up, err := srv.S.Queue.WorkerAlive(); err != nil {
		cause = "redis"
	} else if !up {
		cause = "worker"
	}
	if cause != "" {
		return c.JSON(http.StatusServiceUnavailable, map[string]string{"status": "unhealthy", "cause": cause, "version": Version, "name": app.AppName, "title": app.AppTitle})
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok", "version": Version, "name": app.AppName, "title": app.AppTitle})
}
