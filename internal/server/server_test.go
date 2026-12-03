package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go-webbackup/internal/config"
	"go-webbackup/internal/database"
	"go-webbackup/internal/model"
	"go-webbackup/internal/secret"
	"go-webbackup/internal/service"
)

// fakeQueue keeps the tasks in memory; work() plays the worker.
type fakeQueue struct {
	s       *service.Service
	pending []uint
	notify  []uint
}

func (q *fakeQueue) EnqueueRun(id uint, _ time.Duration) error {
	q.pending = append(q.pending, id)
	return nil
}
func (q *fakeQueue) EnqueueNotify(id uint) error { q.notify = append(q.notify, id); return nil }
func (q *fakeQueue) WorkerAlive() (bool, error)  { return true, nil }
func (q *fakeQueue) CancelRun(id uint) error {
	for i, p := range q.pending {
		if p == id {
			q.pending = append(q.pending[:i], q.pending[i+1:]...)
		}
	}
	return nil
}
func (q *fakeQueue) RunTaskAlive(id uint) (bool, error) {
	for _, p := range q.pending {
		if p == id {
			return true, nil
		}
	}
	return false, nil
}
func (q *fakeQueue) work(ctx context.Context) {
	for len(q.pending) > 0 {
		id := q.pending[0]
		q.pending = q.pending[1:]
		_ = q.s.ExecuteRun(ctx, id)
	}
}

type app struct {
	t   *testing.T
	srv *Server
	q   *fakeQueue
	dir string
}

func newApp(t *testing.T) *app {
	t.Helper()
	dir := t.TempDir()
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	cfg.DataDir, cfg.SecretKeyFile, cfg.AdminPassword = dir, filepath.Join(dir, "k"), "admin-password-1"
	db, err := database.Open(cfg.DBPath())
	if err != nil {
		t.Fatal(err)
	}
	box, _ := secret.Load(cfg.SecretKeyFile, true)
	s := service.New(db, box, cfg, "web")
	q := &fakeQueue{s: s}
	s.Queue = q
	if _, err := s.EnsureAdmin(); err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{model.RoleOperator, model.RoleRead, model.RoleReport} {
		if _, err := s.SaveUser(0, service.UserInput{Username: role + "1", Role: role, Enabled: true, Password: "password-" + role}); err != nil {
			t.Fatal(err)
		}
	}
	return &app{t, New(s, cfg), q, dir}
}

// call sends a request the way the console does; cookie "" sends none.
func (a *app) call(method, path, cookie string, body any) *httptest.ResponseRecorder {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	r := httptest.NewRequest(method, path, rd)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Requested-With", "webbackup")
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: cookieName, Value: cookie})
	}
	w := httptest.NewRecorder()
	a.srv.E.ServeHTTP(w, r)
	return w
}

func (a *app) login(user, pw string) string {
	a.t.Helper()
	w := a.call("POST", "/api/auth/login", "", map[string]string{"username": user, "password": pw})
	if w.Code != 200 {
		a.t.Fatalf("login %s: %d %s", user, w.Code, w.Body)
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == cookieName {
			if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
				a.t.Fatalf("cookie flags: %+v", c)
			}
			return c.Value
		}
	}
	a.t.Fatal("no session cookie")
	return ""
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}
	return v
}

// Every route, as every role: refused exactly when the matrix says so, and never reachable without a session.
func TestPermissionMatrix(t *testing.T) {
	a := newApp(t)
	cookies := map[string]string{
		model.RoleAdmin: a.login("admin", "admin-password-1"), model.RoleOperator: a.login("operator1", "password-operator"),
		model.RoleRead: a.login("read1", "password-read"), model.RoleReport: a.login("report1", "password-report"),
	}
	want := map[string]map[string]bool{ // spot checks written by hand, so the table cannot simply agree with itself
		"POST /api/servers":              {"admin": true},
		"POST /api/jobs/:id/run":         {"admin": true, "operator": true},
		"GET /api/backups/:id/download":  {"admin": true, "operator": true},
		"GET /api/servers":               {"admin": true, "operator": true, "read": true},
		"GET /api/runs":                  {"admin": true, "operator": true, "read": true, "report": true},
		"GET /api/events":                {"admin": true, "report": true},
		"GET /api/users":                 {"admin": true},
		"PUT /api/settings/smtp":         {"admin": true},
		"GET /api/settings":              {"admin": true},
		"PUT /api/settings":              {"admin": true},
		"POST /api/auth/password":        {"admin": true, "operator": true, "read": true, "report": true},
		"DELETE /api/backups/:id":        {"admin": true},
		"POST /api/servers/:id/test":     {"admin": true, "operator": true},
		"POST /api/runs/:id/cancel":      {"admin": true, "operator": true},
		"POST /api/storages/:id/test":    {"admin": true, "operator": true},
		"GET /api/storages/providers":    {"admin": true},
		"GET /api/servers/:id/databases": {"admin": true, "operator": true},
	}
	for _, rt := range a.srv.Routes {
		if rt.Perm == permNone || rt.Action == "auth.logout" {
			continue
		}
		path := strings.ReplaceAll(rt.Path, ":id", "999999")
		if w := a.call(rt.Method, path, "", map[string]string{}); w.Code != 401 {
			t.Errorf("%s %s without a session: %d", rt.Method, rt.Path, w.Code)
		}
		for role, ck := range cookies {
			w := a.call(rt.Method, path, ck, map[string]string{})
			ok := allowed(role, rt.Perm)
			if hand, listed := want[rt.Method+" "+rt.Path]; listed && hand[role] != ok {
				t.Errorf("%s %s as %s: the matrix says %v, the specification says %v", rt.Method, rt.Path, role, ok, hand[role])
			}
			if (w.Code == 403) == ok {
				t.Errorf("%s %s as %s: status %d, allowed=%v", rt.Method, rt.Path, role, w.Code, ok)
			}
		}
	}
	for k := range want {
		found := false
		for _, rt := range a.srv.Routes {
			found = found || rt.Method+" "+rt.Path == k
		}
		if !found {
			t.Errorf("no such route: %s", k)
		}
	}
}

func TestSessionAndCrossSite(t *testing.T) {
	a := newApp(t)
	if w := a.call("POST", "/api/auth/login", "", map[string]string{"username": "admin", "password": "wrong"}); w.Code != 401 {
		t.Fatalf("wrong password: %d", w.Code)
	}
	if w := a.call("POST", "/api/auth/login", "", map[string]string{"username": "nobody", "password": "wrong"}); w.Code != 401 || !strings.Contains(w.Body.String(), "wrong username or password") {
		t.Fatalf("unknown user must look the same: %d %s", w.Code, w.Body)
	}
	ck := a.login("admin", "admin-password-1")
	// a form posted by another site: no custom header, or a foreign Origin
	r := httptest.NewRequest("POST", "/api/servers", strings.NewReader("{}"))
	r.AddCookie(&http.Cookie{Name: cookieName, Value: ck})
	w := httptest.NewRecorder()
	a.srv.E.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("request without X-Requested-With: %d", w.Code)
	}
	r = httptest.NewRequest("POST", "/api/servers", strings.NewReader("{}"))
	r.Header.Set("X-Requested-With", "x")
	r.Header.Set("Origin", "https://evil.example")
	r.AddCookie(&http.Cookie{Name: cookieName, Value: ck})
	w = httptest.NewRecorder()
	a.srv.E.ServeHTTP(w, r)
	if w.Code != 403 || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("foreign origin: %d", w.Code)
	}
	// disabling a user ends the sessions; the last administrator cannot be removed
	op := a.login("operator1", "password-operator")
	users := decode[[]model.User](t, a.call("GET", "/api/users", ck, nil))
	for _, u := range users {
		if u.Username == "operator1" {
			a.call("PUT", "/api/users/"+itoa(u.ID), ck, service.UserInput{Username: u.Username, Role: u.Role, Enabled: false})
		}
		if u.Username == "admin" {
			if w := a.call("PUT", "/api/users/"+itoa(u.ID), ck, service.UserInput{Username: "admin", Role: model.RoleRead, Enabled: true}); w.Code != 409 {
				t.Fatalf("demoting the last administrator: %d", w.Code)
			}
			if w := a.call("DELETE", "/api/users/"+itoa(u.ID), ck, nil); w.Code != 409 {
				t.Fatalf("deleting oneself: %d", w.Code)
			}
		}
	}
	if w := a.call("GET", "/api/auth/me", op, nil); w.Code != 401 {
		t.Fatalf("a disabled user's session must end: %d", w.Code)
	}
	a.call("POST", "/api/auth/logout", ck, nil)
	if w := a.call("GET", "/api/auth/me", ck, nil); w.Code != 401 {
		t.Fatalf("after sign-out: %d", w.Code)
	}
	for i := 0; i < 5; i++ {
		a.call("POST", "/api/auth/login", "", map[string]string{"username": "read1", "password": "nope"})
	}
	if w := a.call("POST", "/api/auth/login", "", map[string]string{"username": "read1", "password": "password-read"}); w.Code != 429 {
		t.Fatalf("throttle: %d", w.Code)
	}
	// deep links get the console, unknown API routes a JSON 404
	if w := a.call("GET", "/api/nope", ck, nil); w.Code != 404 {
		t.Fatalf("unknown API route: %d", w.Code)
	}
}

func itoa(n uint) string { return strconv.FormatUint(uint64(n), 10) }

const fakeMysql = `case "$*" in
*--version*) echo "mysql from 11.4.2-MariaDB" ;;
*"select version()"*) echo 11.4.2-MariaDB ;;
*"show databases"*) printf 'information_schema\nshop\ncrm\nbad\n' ;;
*information_schema.tables*) echo 2 ;;
esac
`

const fakeMysqldump = `[ "$1" = --help ] && exit 0
for a; do db=$a; done
[ "$db" = bad ] && { echo "mysqldump: Got error: 1045: Access denied for user (using password: $MYSQL_PWD)" >&2; exit 2; }
echo "-- dump of $db"; echo "CREATE TABLE t (id int);"; echo "INSERT INTO t VALUES (1);"; echo "-- Dump completed on 2026-12-03"
`

// The whole path of a backup: server, destination, job, run, catalog, download, retention guards and audit.
func TestBackupFlow(t *testing.T) {
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "mysql"), []byte("#!/bin/sh\n"+fakeMysql), 0o755)
	os.WriteFile(filepath.Join(bin, "mysqldump"), []byte("#!/bin/sh\n"+fakeMysqldump), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	a := newApp(t)
	ck := a.login("admin", "admin-password-1")
	dest := filepath.Join(a.dir, "backups")

	if w := a.call("POST", "/api/servers", ck, service.ServerInput{Name: "db 01/x", Engine: "mysql", Host: "h", DBUser: "u", Mode: "direct"}); w.Code != 422 {
		t.Fatalf("server name with other characters: %d", w.Code)
	}
	srv := decode[service.ServerView](t, a.call("POST", "/api/servers", ck, service.ServerInput{Name: "db01", Engine: "mysql", Host: "10.0.0.5", DBUser: "backup", DBPassword: "s3cretPW!", Mode: "direct"}))
	if srv.Port != 3306 || !srv.HasDBPassword {
		t.Fatalf("server: %+v", srv)
	}
	if body := a.call("GET", "/api/servers", ck, nil).Body.String(); strings.Contains(body, "s3cretPW!") || strings.Contains(body, "DBPassword") {
		t.Fatal("a secret came back from the API")
	}
	if w := a.call("POST", "/api/servers/1/test", ck, nil); w.Code != 200 || !strings.Contains(w.Body.String(), "11.4.2-MariaDB") {
		t.Fatalf("test: %d %s", w.Code, w.Body)
	}
	if w := a.call("GET", "/api/servers/1/databases", ck, nil); w.Body.String() != "[\"shop\",\"crm\",\"bad\"]\n" {
		t.Fatalf("databases: %s", w.Body)
	}
	if w := a.call("POST", "/api/storages", ck, service.StorageInput{Name: "disk", Kind: "local", Path: "relative"}); w.Code != 422 {
		t.Fatalf("relative path: %d", w.Code)
	}
	a.call("POST", "/api/storages", ck, service.StorageInput{Name: "disk", Kind: "local", Path: dest})
	if w := a.call("POST", "/api/storages/1/test", ck, nil); w.Code != 204 {
		t.Fatalf("storage test: %d %s", w.Code, w.Body)
	}
	if w := a.call("POST", "/api/jobs", ck, service.JobInput{Name: "nightly", ServerID: 1, StorageID: 1, Scope: "selected"}); w.Code != 422 {
		t.Fatalf("empty selection: %d", w.Code)
	}
	if w := a.call("POST", "/api/jobs", ck, service.JobInput{Name: "nightly", ServerID: 1, StorageID: 1, Scope: "all", Cron: "61 3 * * *"}); w.Code != 422 {
		t.Fatalf("bad cron: %d", w.Code)
	}
	job := service.JobInput{Name: "nightly", ServerID: 1, StorageID: 1, Scope: "all", Cron: "5 3 * * *", RetentionDays: 7, Enabled: true, Notify: "failure", Recipients: "ops@example.com"}
	if w := a.call("POST", "/api/jobs", ck, job); w.Code != 200 {
		t.Fatalf("job: %d %s", w.Code, w.Body)
	}

	// an old backup of each database, older than the retention
	old := time.Now().AddDate(0, 0, -30)
	for i, db := range []string{"shop", "bad"} {
		p := "db01/" + db + "/old.sql.gz"
		os.MkdirAll(filepath.Join(dest, "db01", db), 0o755)
		os.WriteFile(filepath.Join(dest, p), []byte("old"), 0o644)
		a.srv.S.DB.Create(&model.Backup{ID: uint(100 + i), JobID: 1, StorageID: 1, ServerName: "db01", Database: db, Path: p, Status: "stored", CreatedAt: old, Class: "daily"})
	}

	run := decode[model.Run](t, a.call("POST", "/api/jobs/1/run", ck, nil))
	if w := a.call("POST", "/api/jobs/1/run", ck, nil); w.Code != 409 {
		t.Fatalf("a second run of the same job: %d", w.Code)
	}
	if w := a.call("PUT", "/api/storages/1", ck, service.StorageInput{Name: "disk", Kind: "local", Path: dest + "2"}); w.Code != 409 {
		t.Fatalf("moving a destination that holds backups: %d", w.Code)
	}
	a.q.work(context.Background())

	d := decode[service.RunDetail](t, a.call("GET", "/api/runs/"+itoa(run.ID), ck, nil))
	if d.Status != model.StatusPartial || d.OKCount != 2 || d.FailCount != 1 || len(d.Items) != 3 {
		t.Fatalf("run: %s ok=%d fail=%d\n%s", d.Status, d.OKCount, d.FailCount, d.Log)
	}
	for _, it := range d.Items {
		if it.Database == "bad" {
			if it.Status != model.StatusFailed || !strings.Contains(it.Error, "Access denied") || strings.Contains(it.Error, "s3cretPW!") {
				t.Fatalf("failed item must carry the masked tool error: %+v", it)
			}
			continue
		}
		b, err := os.ReadFile(filepath.Join(dest, it.Path))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(b)
		if hex.EncodeToString(sum[:]) != it.SHA256 || int64(len(b)) != it.Bytes {
			t.Fatalf("checksum or size of %s", it.Path)
		}
		zr, _ := gzip.NewReader(bytes.NewReader(b))
		if text, _ := io.ReadAll(zr); !strings.Contains(string(text), "dump of "+it.Database) {
			t.Fatalf("content of %s", it.Path)
		}
		if !strings.HasPrefix(it.Path, "db01/"+it.Database+"/"+it.Database+"-") || !strings.HasSuffix(it.Path, "-"+itoa(it.ID)+".sql.gz") {
			t.Fatalf("name %s", it.Path)
		}
	}
	if m, _ := filepath.Glob(dest + "/db01/bad/*"); len(m) != 1 {
		t.Fatalf("the failed database must keep its old backup and leave nothing new: %v", m)
	}
	if _, err := os.Stat(dest + "/db01/shop/old.sql.gz"); err == nil {
		t.Fatal("the stored database's old backup should be gone (retention)")
	}
	if strings.Contains(d.Log, "s3cretPW!") || !strings.Contains(d.Log, "DELETED db01/shop/old.sql.gz") {
		t.Fatalf("log:\n%s", d.Log)
	}
	if len(a.q.notify) != 1 {
		t.Fatalf("a partial run of a failure-notify job queues one e-mail, got %d", len(a.q.notify))
	}

	list := decode[struct{ Items []model.Backup }](t, a.call("GET", "/api/backups?database=crm", ck, nil))
	if len(list.Items) != 1 {
		t.Fatalf("catalog: %+v", list.Items)
	}
	w := a.call("GET", "/api/backups/"+itoa(list.Items[0].ID)+"/download", ck, nil)
	if w.Code != 200 || int64(w.Body.Len()) != list.Items[0].Bytes || !strings.Contains(w.Header().Get("Content-Disposition"), "crm-") {
		t.Fatalf("download: %d %v", w.Code, w.Header())
	}
	os.Remove(filepath.Join(dest, list.Items[0].Path))
	if w := a.call("GET", "/api/backups/"+itoa(list.Items[0].ID)+"/download", ck, nil); w.Code != 404 {
		t.Fatalf("download of a missing file: %d", w.Code)
	}
	if w := a.call("DELETE", "/api/servers/1", ck, nil); w.Code != 409 || !strings.Contains(w.Body.String(), "nightly") {
		t.Fatalf("deleting a server in use: %d %s", w.Code, w.Body)
	}

	// cancel before the worker takes the run
	run = decode[model.Run](t, a.call("POST", "/api/jobs/1/run", ck, nil))
	if w := a.call("POST", "/api/runs/"+itoa(run.ID)+"/cancel", ck, nil); w.Code != 204 {
		t.Fatalf("cancel: %d %s", w.Code, w.Body)
	}
	if d := decode[service.RunDetail](t, a.call("GET", "/api/runs/"+itoa(run.ID), ck, nil)); d.Status != model.StatusCancelled {
		t.Fatalf("cancelled run is %s", d.Status)
	}

	// the audit trail has it all, without a secret, and exports safely
	a.call("POST", "/api/auth/login", "", map[string]string{"username": "=cmd()", "password": "x"})
	ev := a.call("GET", "/api/events?limit=500", ck, nil).Body.String()
	for _, action := range []string{"server.create", "server.test", "storage.create", "job.create", "job.run", "backup.download", "run.cancel", "auth.login"} {
		if !strings.Contains(ev, `"action":"`+action+`"`) {
			t.Errorf("audit lacks %s", action)
		}
	}
	if strings.Contains(ev, "s3cretPW!") || !strings.Contains(ev, "secrets set: db_password") {
		t.Fatal("audit must name the secret field and never its value")
	}
	if csv := a.call("GET", "/api/events.csv", ck, nil).Body.String(); !strings.Contains(csv, "'=cmd()") {
		t.Fatalf("a formula-like username must be neutralised in the CSV:\n%s", csv)
	}
	sys := a.call("GET", "/api/events?kind=system", ck, nil).Body.String()
	if !strings.Contains(sys, "run.end") || !strings.Contains(sys, "retention.delete") {
		t.Fatalf("system log: %s", sys)
	}
}
