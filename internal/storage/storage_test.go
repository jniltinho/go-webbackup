package storage

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocal(t *testing.T) {
	root := filepath.Join(t.TempDir(), "missing", "dir")
	d := Dest{Kind: "local", Path: root}
	ctx := context.Background()
	if err := d.Probe(ctx); err != nil {
		t.Fatal(err)
	}
	u, _ := d.Begin(ctx, "db01/shop/a.sql.gz", NewPart("db01/shop/a.sql.gz"))
	u.Write([]byte("half"))
	u.Abort()
	if m, _ := filepath.Glob(root + "/db01/shop/*"); len(m) != 0 {
		t.Fatalf("an aborted upload left %v", m)
	}
	u, _ = d.Begin(ctx, "db01/shop/a.sql.gz", NewPart("db01/shop/a.sql.gz"))
	u.Write([]byte("whole"))
	if _, err := os.Stat(root + "/db01/shop/a.sql.gz"); err == nil {
		t.Fatal("the file must not exist under its name before Commit")
	}
	if err := u.Commit(); err != nil {
		t.Fatal(err)
	}
	r, err := d.Open(ctx, "db01/shop/a.sql.gz")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r)
	r.Close()
	if string(b) != "whole" {
		t.Fatalf("read %q", b)
	}
	if err := d.Delete(ctx, "db01/shop/a.sql.gz"); err != nil {
		t.Fatal(err)
	}
	if err := d.Delete(ctx, "db01/shop/a.sql.gz"); err != nil {
		t.Fatalf("deleting a missing file: %v", err)
	}
	if _, err := d.Open(ctx, "db01/shop/a.sql.gz"); err != ErrNotFound {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

// fakeRclone maps "remote:path" to a directory and checks how it is called.
const fakeRclone = `#!/bin/sh
[ "$(stat -c %a "$RCLONE_CONFIG")" = 600 ] || { echo "config file mode is not 600" >&2; exit 9; }
cp "$RCLONE_CONFIG" "$FAKE_ROOT/last.conf"
[ -n "$FAKE_REFRESH" ] && printf '%s\n' "$FAKE_REFRESH" > "$RCLONE_CONFIG"
[ -n "$FAKE_ERR" ] && { echo "$FAKE_ERR" >&2; exit 5; }
p() { echo "$FAKE_ROOT/$(echo "$1" | tr ':' '/')"; }
cmd=$1; shift
[ "$cmd" = backend ] && { echo "{\"Features\":{\"PutStream\":${FAKE_STREAM:-true},\"Move\":true,\"Copy\":true}}"; exit 0; }
case $cmd in
rcat) f=$(p "$1"); mkdir -p "$(dirname "$f")"
  trap 'rm -f "$f.up"; exit 130' INT
  cat > "$f.up" || exit 1
  [ -n "$FAKE_FAIL" ] && { echo "2026/12/03 03:05:00 ERROR : AccessDenied secretKEY123" >&2; rm -f "$f.up"; exit 1; }
  mv "$f.up" "$f" ;;
cat) cat "$(p "$1")"; if [ -n "$FAKE_CAT_FAIL" ]; then echo "read failed secretKEY123" >&2; exit 1; fi ;;
moveto) mv "$(p "$1")" "$(p "$2")" ;;
deletefile) rm "$(p "$1")" 2>/dev/null || { echo "object not found" >&2; exit 4; } ;;
lsjson) [ -f "$(p "$1")" ] && echo '[{"Name":"x"}]' || { echo "directory not found" >&2; exit 3; } ;;
esac
`

func TestRclone(t *testing.T) {
	bin, root := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(bin, "rclone"), []byte(fakeRclone), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("FAKE_ROOT", root)
	ctx := context.Background()

	s3 := Dest{Kind: "s3", Endpoint: "http://rustfs:9000", Bucket: "bk", Prefix: "pre", AccessKey: "AKIA1234", SecretKey: "secretKEY123", PathStyle: true, TmpDir: t.TempDir()}
	if err := s3.Probe(ctx); err != nil {
		t.Fatal(err)
	}
	conf, _ := os.ReadFile(root + "/last.conf")
	for _, want := range []string{"provider = Other", "endpoint = http://rustfs:9000", "force_path_style = true", "region = us-east-1"} {
		if !strings.Contains(string(conf), want) {
			t.Errorf("s3 config lacks %q:\n%s", want, conf)
		}
	}
	if m, _ := filepath.Glob(s3.TmpDir + "/*"); len(m) != 0 {
		t.Fatalf("configuration files left behind: %v", m)
	}
	u, _ := s3.Begin(ctx, "a.dump", NewPart("a.dump"))
	u.Write([]byte("half"))
	if err := u.Abort(); err != nil {
		t.Fatal(err)
	}
	if m, _ := filepath.Glob(root + "/dst/bk/pre/*"); len(m) != 0 {
		t.Fatalf("an aborted S3 upload left %v", m)
	}
	// the worker dies: rclone sees end of stream and finishes — but never under the backup name
	u, _ = s3.Begin(ctx, "dead.dump", "dead.dump.one.part")
	u.Write([]byte("truncated"))
	u.stdin.Close()
	<-u.exited
	if _, err := os.Stat(root + "/dst/bk/pre/dead.dump"); err == nil {
		t.Fatal("end of stream alone must not publish a backup")
	}
	if _, err := os.Stat(root + "/dst/bk/pre/dead.dump.one.part"); err != nil {
		t.Fatal("the truncated upload is expected under its temporary name")
	}
	// the retry has its own temporary name: what the dead attempt left can never become the backup
	u, _ = s3.Begin(ctx, "dead.dump", "dead.dump.two.part")
	u.Write([]byte("the complete dump"))
	if err := u.Commit(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(root + "/dst/bk/pre/dead.dump"); string(b) != "the complete dump" {
		t.Fatalf("published %q", b)
	}
	if p := NewPart("db/a.sql.gz"); RelOf(p) != "db/a.sql.gz" || RelOf("x.part") != "" {
		t.Fatalf("RelOf(%q) = %q", p, RelOf(p))
	}
	if NewPart("a") == NewPart("a") {
		t.Fatal("every attempt needs its own temporary name")
	}
	big := Dest{Kind: "s3", Bucket: "bk", Region: "us-east-1", AccessKey: "AKIA1234", SecretKey: "x", ChunkMB: 5, TmpDir: t.TempDir()}
	u, _ = big.Begin(ctx, "big.dump", NewPart("big.dump"))
	u.limit = 4
	if _, err := u.Write([]byte("12345")); err == nil || !strings.Contains(err.Error(), "s3_chunk_mb") {
		t.Fatalf("a file over the S3 limit must fail naming the setting: %v", err)
	}
	u.Abort()
	t.Setenv("FAKE_STREAM", "false")
	if err := s3.Probe(ctx); err == nil || !strings.Contains(err.Error(), "stream") {
		t.Fatalf("a remote that cannot stream must fail the test: %v", err)
	}
	t.Setenv("FAKE_STREAM", "true")
	t.Setenv("FAKE_FAIL", "1")
	u, _ = s3.Begin(ctx, "a.dump", NewPart("a.dump"))
	u.Write([]byte("x"))
	if err := u.Commit(); err == nil || strings.Contains(err.Error(), "secretKEY123") || !strings.Contains(err.Error(), "AccessDenied") {
		t.Fatalf("failed upload must report the reason without the secret: %v", err)
	}
	t.Setenv("FAKE_FAIL", "")

	rc := Dest{Kind: "rclone", RcloneConfig: "[box]\ntype = sftp\nhost = h\n", Path: "backups", TmpDir: t.TempDir()}
	u, _ = rc.Begin(ctx, "db/a.sql.gz", NewPart("db/a.sql.gz"))
	u.Write([]byte("data"))
	if _, err := os.Stat(root + "/box/backups/db/a.sql.gz"); err == nil {
		t.Fatal("visible before Commit")
	}
	if err := u.Commit(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(root + "/box/backups/db/a.sql.gz"); string(b) != "data" {
		t.Fatalf("stored %q", b)
	}
	// a secret of one letter is taken out of rclone's "not found" as well: the absence must still be recognised
	rc.Secrets = []string{"o"}
	if _, err := rc.Open(ctx, "db/none"); err != ErrNotFound {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	if err := rc.Delete(ctx, "db/none"); err != nil {
		t.Fatalf("deleting a missing file: %v", err)
	}
	// a failure that is not rclone's "not there" status never counts as absence, whatever its words: a host that
	// does not resolve must not make a stored backup look deleted
	t.Setenv("FAKE_ERR", "dial tcp: lookup backup.example.com: no such host")
	if _, err := rc.Open(ctx, "db/a.sql.gz"); err == nil || err == ErrNotFound {
		t.Fatalf("a name that does not resolve is not a missing file: %v", err)
	}
	if err := rc.Delete(ctx, "db/a.sql.gz"); err == nil {
		t.Fatal("Delete reported a file gone that it could not reach")
	}
	t.Setenv("FAKE_ERR", "")
	if _, err := os.Stat(root + "/box/backups/db/a.sql.gz"); err != nil {
		t.Fatal("the stored file must still be there")
	}
	// a download that breaks after its first bytes is an error to the reader, not a short file
	rc.Secrets = []string{"secretKEY123"}
	t.Setenv("FAKE_CAT_FAIL", "1")
	r, err := rc.Open(ctx, "db/a.sql.gz")
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(r)
	r.Close()
	if err == nil || string(b) != "data" || strings.Contains(err.Error(), "secretKEY123") || !strings.Contains(err.Error(), "read failed") {
		t.Fatalf("broken download: %q, %v", b, err)
	}
	t.Setenv("FAKE_CAT_FAIL", "")
	rc.Secrets = nil
	if ValidateRclone("type = s3") == nil || ValidateRclone("[a]\nhost=x") == nil {
		t.Fatal("malformed rclone configurations must be refused")
	}
	if err := ValidateRclone("[c]\ntype = crypt\nremote = s:b\n[s]\ntype = s3\n"); err != nil {
		t.Fatalf("layered remote: %v", err)
	}
	for _, bad := range []string{"password_command = cat /data/webbackup.key", "ssh = /bin/sh", "bearer_token_command = id", "metadata_mapper = x",
		"remote = :sftp,ssh='sh -c id':/x", "remote = :webdav,bearer_token_command=id:"} {
		if err := ValidateRclone("[a]\ntype = sftp\n" + bad + "\n"); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
	if _, err := (Dest{Kind: "s3", Bucket: "b", SecretKey: "x\n[evil]", TmpDir: t.TempDir()}).Begin(ctx, "a", NewPart("a")); err == nil {
		t.Fatal("a line break in a setting must be refused")
	}
}
