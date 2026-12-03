package engine

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go-webbackup/internal/executor"
)

// fakeTools puts scripts named like the real tools first on PATH; FAKE says how the dump tool behaves.
func fakeTools(t *testing.T, tools map[string]string) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range tools {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
}

const fakeMysql = `case "$*" in
*"select version()"*) echo 11.3.2-MariaDB ;;
*--version*) echo "mysql  Ver 8.0.40 for Linux" ;;
*"show databases"*) printf 'information_schema\nshop\nsys\ncrm\n' ;;
*information_schema.tables*) echo "${FAKE_TABLES:-2}" ;;
esac
`

const fakeMysqldump = `[ "$1" = --help ] && { [ -n "$FAKE_COLSTATS" ] && echo "  --column-statistics"; exit 0; }
echo "$*" > "$FAKE_ARGS"
[ -n "$MYSQL_PWD" ] || { echo "no password in the environment" >&2; exit 1; }
echo "-- MariaDB dump"
case "$FAKE" in
fail) echo "mysqldump: Got error: 1045: Access denied" >&2; exit 2 ;;
truncated) echo "CREATE TABLE t (id int);"; exit 0 ;;
notables) ;;
*) echo "CREATE TABLE t (id int);"; echo "INSERT INTO t VALUES (1);" ;;
esac
echo "-- Dump completed on 2026-12-03"
`

func TestMySQL(t *testing.T) {
	args := filepath.Join(t.TempDir(), "args")
	t.Setenv("FAKE_ARGS", args)
	fakeTools(t, map[string]string{"mysql": fakeMysql, "mysqldump": fakeMysqldump})
	e, _ := New(Conn{Engine: "mysql", Host: "db", Port: 3306, User: "u", Password: "p'w"})
	ctx, ex := context.Background(), executor.Local{}

	if v, err := e.Version(ctx, ex); err != nil || v != "11.3.2-MariaDB" {
		t.Fatalf("version %q %v", v, err)
	}
	if dbs, err := e.Databases(ctx, ex); err != nil || strings.Join(dbs, ",") != "shop,crm" {
		t.Fatalf("databases %v %v", dbs, err)
	}

	dump := func(mode string) (string, error) {
		t.Setenv("FAKE", mode)
		var buf bytes.Buffer
		err := e.Dump(ctx, ex, "shop", &buf)
		if err != nil {
			return "", err
		}
		zr, zerr := gzip.NewReader(&buf)
		if zerr != nil {
			t.Fatal(zerr)
		}
		b, _ := io.ReadAll(zr)
		return string(b), nil
	}
	if out, err := dump("ok"); err != nil || !strings.Contains(out, "INSERT INTO t") {
		t.Fatalf("valid dump: %v", err)
	}
	if a, _ := os.ReadFile(args); strings.Contains(string(a), "column-statistics") || strings.Contains(string(a), "p'w") {
		t.Fatalf("args %q", a)
	}
	if _, err := dump("fail"); err == nil || !strings.Contains(err.Error(), "Access denied") || strings.Contains(err.Error(), "exit=") {
		t.Fatalf("failed tool: %v", err)
	}
	if _, err := dump("truncated"); err == nil || !strings.Contains(err.Error(), "completion marker") {
		t.Fatalf("truncated: %v", err)
	}
	if _, err := dump("notables"); err == nil || !strings.Contains(err.Error(), "has 2 tables") {
		t.Fatalf("dump without its tables: %v", err)
	}
	t.Setenv("FAKE_TABLES", "0")
	if _, err := dump("notables"); err != nil {
		t.Fatalf("an empty database is a valid backup: %v", err)
	}
	t.Setenv("FAKE_COLSTATS", "1")
	if _, err := dump("ok"); err != nil {
		t.Fatal(err)
	}
	if a, _ := os.ReadFile(args); !strings.Contains(string(a), "--column-statistics=0") {
		t.Fatalf("a MySQL 8 client must get --column-statistics=0: %q", a)
	}
	// hostile names stay one argument after the option terminator; TLS flags follow the client family
	e, _ = New(Conn{Engine: "mysql", Host: "db", Port: 3306, User: "u", Password: "p", TLS: "require"})
	for _, name := range []string{"--result-file=/tmp/x", "a b; id", "o'neil"} {
		var buf bytes.Buffer
		if err := e.Dump(ctx, ex, name, &buf); err != nil {
			t.Fatalf("dump of %q: %v", name, err)
		}
		a, _ := os.ReadFile(args)
		if !strings.HasSuffix(strings.TrimSpace(string(a)), "-B -- "+name) || !strings.Contains(string(a), "--ssl-mode=REQUIRED") {
			t.Fatalf("args for %q: %q", name, a)
		}
	}
}

func TestMissingTool(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	e, _ := New(Conn{Engine: "postgres", Host: "db", Port: 5432, User: "u"})
	// sh itself is not on this PATH, so run it by its full path through a tiny executor
	_, err := e.Version(context.Background(), shAt("/bin/sh"))
	if err == nil || !strings.Contains(err.Error(), "pg_dump not found") {
		t.Fatalf("missing tool must be named: %v", err)
	}
}

func TestPostgres(t *testing.T) {
	fakeTools(t, map[string]string{
		"psql": `case "$*" in *server_version*) echo 17.2 ;; *) printf 'app\npostgres\n' ;; esac`,
		"pg_dump": `[ "$PGDATABASE" = "a=b" ] || { echo "wrong database $PGDATABASE" >&2; exit 1; }
[ "$FAKE" = fail ] && { echo "pg_dump: error: connection failed" >&2; exit 1; }
[ "$FAKE" = junk ] && { echo "not an archive"; exit 0; }
printf 'PGDMP\001\016data'`,
		"pg_dumpall": `case "$*" in *no-role-passwords*) echo "CREATE ROLE app;"; echo "-- PostgreSQL database cluster dump complete" ;; *) echo "permission denied for table pg_authid" >&2; exit 1 ;; esac`,
	})
	e, _ := New(Conn{Engine: "postgres", Host: "db", Port: 5432, User: "u", Password: "x"})
	ctx, ex := context.Background(), executor.Local{}
	if dbs, err := e.Databases(ctx, ex); err != nil || len(dbs) != 2 {
		t.Fatalf("databases %v %v", dbs, err)
	}
	var buf bytes.Buffer
	if err := e.Dump(ctx, ex, "a=b", &buf); err != nil || !bytes.HasPrefix(buf.Bytes(), []byte("PGDMP")) {
		t.Fatalf("dump: %v", err)
	}
	t.Setenv("FAKE", "fail")
	if err := e.Dump(ctx, ex, "a=b", io.Discard); err == nil || !strings.Contains(err.Error(), "connection failed") {
		t.Fatalf("failed pg_dump: %v", err)
	}
	t.Setenv("FAKE", "junk")
	if err := e.Dump(ctx, ex, "a=b", io.Discard); err == nil {
		t.Fatal("output that is not an archive must be refused")
	}
	buf.Reset()
	if err := e.(GlobalsDumper).DumpGlobals(ctx, ex, &buf); err != nil {
		t.Fatalf("globals must fall back to --no-role-passwords: %v", err)
	}
}

func TestScanLongLines(t *testing.T) {
	text := "CREATE TABLE a;\nINSERT " + strings.Repeat("x", 200<<10) + "CREATE TABLE fake\nCREATE TABLE b;\n-- Dump completed"
	seen, done, err := scan(strings.NewReader(text), "CREATE TABLE", "-- Dump completed")
	if err != nil || seen != 2 || !done {
		t.Fatalf("seen=%d done=%v err=%v", seen, done, err)
	}
}

type shAt string

func (s shAt) Close() error { return nil }
func (s shAt) Run(ctx context.Context, script string, w io.Writer) (string, error) {
	// same as executor.Local, with an absolute shell
	dir, _ := os.MkdirTemp("", "sh")
	defer os.RemoveAll(dir)
	os.Symlink(string(s), filepath.Join(dir, "sh"))
	old := os.Getenv("PATH")
	os.Setenv("PATH", dir)
	defer os.Setenv("PATH", old)
	return executor.Local{}.Run(ctx, script, w)
}
