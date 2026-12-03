// Package engine builds the scripts that test, list and dump a database server with its native tools, and checks
// that a dump is complete before anyone treats it as a backup.
package engine

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"go-webbackup/internal/executor"
)

// Conn is how the dump tools reach the database (from the machine the script runs on).
type Conn struct {
	Engine   string // mysql | postgres
	Host     string
	Port     int
	User     string
	Password string
	TLS      string // "" or default | disable | require | verify
}

// Engine is one database product.
type Engine interface {
	// Version returns the server version and fails when a tool the dump needs is missing.
	Version(ctx context.Context, ex executor.Executor) (string, error)
	// Databases lists the databases worth backing up (no system ones).
	Databases(ctx context.Context, ex executor.Executor) ([]string, error)
	// Dump writes the backup file of db to w and returns an error unless the dump is complete.
	Dump(ctx context.Context, ex executor.Executor, db string, w io.Writer) error
	// Ext is the backup file extension.
	Ext() string
}

// GlobalsDumper is an engine with server-wide objects outside any database (PostgreSQL roles and tablespaces).
type GlobalsDumper interface {
	DumpGlobals(ctx context.Context, ex executor.Executor, w io.Writer) error
}

// New returns the engine of c.
func New(c Conn) (Engine, error) {
	switch c.Engine {
	case "mysql":
		return mysql{c}, nil
	case "postgres":
		return postgres{c}, nil
	}
	return nil, fmt.Errorf("unknown engine %q", c.Engine)
}

var q = executor.Quote

// Z is the compressor: pigz uses every core and still writes a standard gzip stream.
const needGzip = `Z=$(command -v pigz || command -v gzip) || { echo "gzip not found on this host" >&2; exit 127; }` + "\n"

func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// ── MySQL / MariaDB ──────────────────────────────────────────────────────────────────────────────────────────

type mysql struct{ c Conn }

var mysqlSystem = map[string]bool{"information_schema": true, "performance_schema": true, "sys": true, "test": true}

func (m mysql) Ext() string { return ".sql.gz" }

// pre exports the password (never an argument) and finds the client, which MariaDB 11 renamed.
func (m mysql) pre() string {
	s := "export MYSQL_PWD=" + q(m.c.Password) + "\n" +
		`C=$(command -v mysql || command -v mariadb) || { echo "mysql client not found on this host" >&2; exit 127; }` + "\n" +
		`D=$(command -v mysqldump || command -v mariadb-dump) || { echo "mysqldump not found on this host" >&2; exit 127; }` + "\n"
	// the two client families spell TLS differently
	switch m.c.TLS {
	case "disable": // a server without TLS, which newer clients refuse by default
		s += `if "$C" --version 2>&1 | grep -qi mariadb; then T="--skip-ssl"; else T="--ssl-mode=DISABLED"; fi` + "\n"
	case "require":
		s += `if "$C" --version 2>&1 | grep -qi mariadb; then T="--ssl --skip-ssl-verify-server-cert"; else T="--ssl-mode=REQUIRED"; fi` + "\n"
	case "verify":
		s += `if "$C" --version 2>&1 | grep -qi mariadb; then T="--ssl --ssl-verify-server-cert"; else T="--ssl-mode=VERIFY_IDENTITY"; fi` + "\n"
	default:
		s += `T=""` + "\n"
	}
	return s
}

func (m mysql) args() string {
	return "-u " + q(m.c.User) + " -h " + q(m.c.Host) + " -P " + strconv.Itoa(m.c.Port)
}

func (m mysql) query(sql string) string {
	return m.pre() + `"$C" ` + m.args() + " $T --connect-timeout=15 -N -s -e " + q(sql) + "\n"
}

func (m mysql) Version(ctx context.Context, ex executor.Executor) (string, error) {
	out, err := executor.Output(ctx, ex, needGzip+m.query("select version()"))
	return strings.TrimSpace(out), err
}

func (m mysql) Databases(ctx context.Context, ex executor.Executor) ([]string, error) {
	out, err := executor.Output(ctx, ex, m.query("show databases"))
	if err != nil {
		return nil, err
	}
	var dbs []string
	for _, d := range lines(out) {
		if !mysqlSystem[d] {
			dbs = append(dbs, d)
		}
	}
	return dbs, nil
}

func (m mysql) Dump(ctx context.Context, ex executor.Executor, db string, w io.Writer) error {
	// the name goes as a hex literal: no quoting rule of any SQL mode can break it
	out, err := executor.Output(ctx, ex, m.query(
		"select count(*) from information_schema.tables where table_type='BASE TABLE' and table_schema=convert(0x"+
			hex.EncodeToString([]byte(db))+" using utf8mb4)"))
	if err != nil {
		return err
	}
	tables, _ := strconv.Atoi(strings.TrimSpace(out))
	// --column-statistics: a MySQL 8 client asks for a table MariaDB does not have and the dump dies after the
	// header. POSIX sh has no pipefail, so the dump's own status travels as the last stderr line.
	script := m.pre() + needGzip +
		`X=""; "$D" --help 2>/dev/null | grep -q -- column-statistics && X="--column-statistics=0"` + "\n" +
		// --opt implies --quick: rows are streamed, a huge table is never held in memory
		`{ "$D" ` + m.args() + ` $T $X --single-transaction --opt --hex-blob --max-allowed-packet=1G -e -c -R --triggers -B -- ` + q(db) +
		`; echo "exit=$?" >&2; } | "$Z" -c` + "\n"
	seen, done, err := runGzip(ctx, ex, script, w, "CREATE TABLE", "-- Dump completed")
	switch {
	case err != nil:
		return err
	case !done:
		return errors.New("incomplete dump: the completion marker is missing")
	case tables > 0 && seen == 0:
		return fmt.Errorf("incomplete dump: the database has %d tables and the dump has none", tables)
	}
	return nil
}

// ── PostgreSQL ───────────────────────────────────────────────────────────────────────────────────────────────

type postgres struct{ c Conn }

func (p postgres) Ext() string { return ".dump" }

func (p postgres) pre() string {
	tls := ""
	switch p.c.TLS {
	case "disable":
		tls = "export PGSSLMODE=disable\n"
	case "require":
		tls = "export PGSSLMODE=require\n"
	case "verify":
		tls = "export PGSSLMODE=verify-full PGSSLROOTCERT=system\n"
	}
	return "export PGPASSWORD=" + q(p.c.Password) + "\nexport PGCONNECT_TIMEOUT=15\n" + tls +
		`command -v pg_dump >/dev/null || { echo "pg_dump not found on this host" >&2; exit 127; }` + "\n"
}

func (p postgres) args() string {
	return "--no-password -h " + q(p.c.Host) + " -p " + strconv.Itoa(p.c.Port) + " -U " + q(p.c.User)
}

func (p postgres) query(sql string) string {
	return p.pre() + `command -v psql >/dev/null || { echo "psql not found on this host" >&2; exit 127; }` + "\n" +
		"psql " + p.args() + " -d postgres -At -c " + q(sql) + "\n"
}

func (p postgres) Version(ctx context.Context, ex executor.Executor) (string, error) {
	out, err := executor.Output(ctx, ex, p.query("show server_version"))
	return strings.TrimSpace(out), err
}

func (p postgres) Databases(ctx context.Context, ex executor.Executor) ([]string, error) {
	out, err := executor.Output(ctx, ex, p.query("select datname from pg_database where not datistemplate and datallowconn order by 1"))
	if err != nil {
		return nil, err
	}
	return lines(out), nil
}

func (p postgres) Dump(ctx context.Context, ex executor.Executor, db string, w io.Writer) error {
	// PGDATABASE, not -d: a name with "=" given to -d is read as a connection string
	script := p.pre() + "export PGDATABASE=" + q(db) + "\nexec pg_dump -Fc " + p.args() + "\n"
	head := &headWriter{w: w}
	stderr, err := ex.Run(ctx, script, head)
	if err != nil {
		return toolError(ctx, stderr, err)
	}
	if !bytes.Equal(head.head, []byte("PGDMP")) {
		return errors.New("incomplete dump: not a PostgreSQL archive")
	}
	return nil
}

// DumpGlobals writes roles and tablespaces. Reading password hashes needs a superuser; any other user gets the
// roles without them.
func (p postgres) DumpGlobals(ctx context.Context, ex executor.Executor, w io.Writer) error {
	cmd := "pg_dumpall --globals-only " + p.args()
	script := p.pre() + needGzip +
		"G=$(" + cmd + " 2>/dev/null) || G=$(" + cmd + " --no-role-passwords); S=$?\n" +
		`printf '%s\n' "$G" | "$Z" -c; echo "exit=$S" >&2` + "\n"
	_, done, err := runGzip(ctx, ex, script, w, "CREATE ROLE", "-- PostgreSQL database cluster dump complete")
	if err == nil && !done {
		err = errors.New("incomplete dump: the completion marker is missing")
	}
	return err
}

type headWriter struct {
	w    io.Writer
	head []byte
}

func (h *headWriter) Write(p []byte) (int, error) {
	if n := 5 - len(h.head); n > 0 {
		h.head = append(h.head, p[:min(n, len(p))]...)
	}
	return h.w.Write(p)
}

// ── verification ─────────────────────────────────────────────────────────────────────────────────────────────

var exitLine = regexp.MustCompile(`(?m)^exit=(\d+)\s*$`)

func toolError(ctx context.Context, stderr string, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if stderr = strings.TrimSpace(exitLine.ReplaceAllString(stderr, "")); stderr != "" {
		if l := strings.Split(stderr, "\n"); len(l) > 3 {
			stderr = strings.Join(l[len(l)-3:], "\n")
		}
		return errors.New(stderr)
	}
	return err
}

// runGzip runs a script whose stdout is a gzip stream and whose last stderr line is "exit=N" (the status of the
// dump tool), copies the stream to w, and reads it on the same pass: how many lines start with count, and whether
// one starts with trailer.
func runGzip(ctx context.Context, ex executor.Executor, script string, w io.Writer, count, trailer string) (seen int, done bool, err error) {
	pr, pw := io.Pipe()
	type result struct {
		seen int
		done bool
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		var r result
		if zr, zerr := gzip.NewReader(pr); zerr != nil {
			r.err = zerr
		} else {
			r.seen, r.done, r.err = scan(zr, count, trailer)
		}
		_, _ = io.Copy(io.Discard, pr) // never block the writer
		ch <- r
	}()
	stderr, runErr := ex.Run(ctx, script, io.MultiWriter(w, pw))
	pw.Close()
	r := <-ch
	if runErr != nil {
		return 0, false, toolError(ctx, stderr, runErr)
	}
	if m := exitLine.FindAllStringSubmatch(stderr, -1); len(m) == 0 || m[len(m)-1][1] != "0" {
		return 0, false, toolError(ctx, stderr, errors.New("the dump tool failed"))
	}
	if r.err != nil {
		return 0, false, fmt.Errorf("incomplete dump: %w", r.err)
	}
	return r.seen, r.done, nil
}

// scan reads text whose lines may be megabytes long (extended inserts) looking only at how lines begin.
func scan(r io.Reader, count, trailer string) (seen int, done bool, err error) {
	br := bufio.NewReaderSize(r, 64<<10)
	start := true
	for {
		line, rerr := br.ReadSlice('\n')
		if start && len(line) > 0 {
			if bytes.HasPrefix(line, []byte(count)) {
				seen++
			}
			if bytes.HasPrefix(line, []byte(trailer)) {
				done = true
			}
		}
		switch rerr {
		case nil:
			start = true
		case bufio.ErrBufferFull:
			start = false
		case io.EOF:
			return seen, done, nil
		default:
			return seen, done, rerr
		}
	}
}
