// Package storage writes, reads and deletes backup files in a destination: a local directory (plain files), an
// S3-compatible bucket or any rclone remote (both through the rclone binary).
//
// A backup is streamed in while it is being dumped and becomes visible under its name only on Commit; Abort
// leaves nothing. Nothing is ever staged on the platform's own disk.
package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
)

// Dest is a destination with its secrets in clear (built by the service for one operation).
type Dest struct {
	Kind         string // s3 | local | rclone
	Endpoint     string
	Region       string
	Bucket       string
	Prefix       string
	AccessKey    string
	SecretKey    string
	PathStyle    bool
	Path         string   // local directory, or path inside the rclone remote
	RcloneConfig string   // one rclone.conf section, for Kind "rclone"
	Keep         *Keeper  // takes the configuration rclone rewrote (a refreshed token); nil keeps nothing
	Secrets      []string // secret values of the configuration, removed from rclone's error text
	TmpDir       string   // private directory for the short-lived rclone configuration
	ChunkMB      int      // S3 part size; a file is at most 10 000 parts
}

// ErrNotFound is a file that is not in the destination.
var ErrNotFound = errors.New("file not found in the destination")

var section = regexp.MustCompile(`(?m)^\s*\[([^\]\r\n]+)\]\s*$`)

var (
	confKey = regexp.MustCompile(`^\s*([A-Za-z0-9_]+)\s*=`)
	// options that make rclone start a program of the operator's choosing
	runsCommand = regexp.MustCompile(`command|program|^ssh$|^metadata_mapper$`)
	// the same options given inline in a value: remote = :sftp,ssh='…':path
	inlineCommand = regexp.MustCompile(`(?i)[,:]\s*(\w*command\w*|\w*program\w*|ssh|metadata_mapper)\s*=`)
	// a section's name is a remote's name, by rclone's own rule. One that begins with ":" would be read as a
	// backend made on the spot, its options — the program to run among them — written in the name itself
	remoteName = regexp.MustCompile(`^[\w\p{L}\p{N}.+@][\w\p{L}\p{N} .+@-]*$`)
)

// ValidateRclone checks an rclone configuration: at least one section (the first is the remote used, the others
// what it wraps), a type in the first, and no option that runs an external command.
func ValidateRclone(conf string) error {
	first := section.FindStringIndex(conf)
	if first == nil {
		return errors.New("the rclone configuration has no [section]")
	}
	body := conf[first[1]:]
	if next := section.FindStringIndex(body); next != nil {
		body = body[:next[0]]
	}
	if !regexp.MustCompile(`(?m)^\s*type\s*=\s*\S+`).MatchString(body) {
		return errors.New("the first rclone section has no type")
	}
	for _, line := range strings.Split(conf, "\n") {
		if l := strings.TrimSpace(line); strings.HasPrefix(l, "[") {
			if name, closed := strings.CutSuffix(l[1:], "]"); !closed || !remoteName.MatchString(name) {
				return errors.New("an rclone section name may hold only letters, digits, space and _ . + @ -")
			}
			continue
		}
		m := confKey.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if runsCommand.MatchString(strings.ToLower(m[1])) {
			return fmt.Errorf("the rclone option %q runs an external command and is not allowed", m[1])
		}
		if inlineCommand.MatchString(line[len(m[0]):]) {
			return fmt.Errorf("the value of %q embeds an option that runs an external command", m[1])
		}
	}
	return nil
}

// remote returns the rclone configuration text and the rclone path of rel.
func (d Dest) remote(rel string) (conf, target string, err error) {
	switch d.Kind {
	case "s3":
		for _, v := range []string{d.Endpoint, d.Region, d.Bucket, d.Prefix, d.AccessKey, d.SecretKey} {
			if strings.ContainsAny(v, "\r\n") {
				return "", "", errors.New("storage settings must not contain line breaks")
			}
		}
		provider, region := "Other", d.Region
		if d.Endpoint == "" {
			provider = "AWS"
		} else if region == "" {
			region = "us-east-1"
		}
		// chunk_size: a stream of unknown size is cut in at most 10 000 parts, so 64Mi allows 625 GiB per
		// file for 128 MiB of memory.
		conf = fmt.Sprintf("[dst]\ntype = s3\nprovider = %s\nenv_auth = false\naccess_key_id = %s\nsecret_access_key = %s\n"+
			"region = %s\nendpoint = %s\nforce_path_style = %t\nno_check_bucket = true\nchunk_size = %dMi\nupload_concurrency = 2\n",
			provider, d.AccessKey, d.SecretKey, region, d.Endpoint, d.PathStyle, max(d.ChunkMB, 5))
		return conf, "dst:" + path.Join(d.Bucket, d.Prefix, rel), nil
	case "rclone":
		conf = d.config()
		if err := ValidateRclone(conf); err != nil {
			return "", "", err
		}
		name := strings.TrimSpace(section.FindStringSubmatch(conf)[1])
		// one line break at the end, as rclone writes it: an untouched file must compare equal
		return strings.TrimRight(conf, "\r\n") + "\n", name + ":" + path.Join(d.Path, rel), nil
	}
	return "", "", fmt.Errorf("unknown storage kind %q", d.Kind)
}

// config is the rclone configuration to use now: what rclone last rewrote, or what is stored.
func (d Dest) config() string {
	if c := d.Keep.current(); c != "" {
		return c
	}
	return d.RcloneConfig
}

// rclone prepares an rclone command for rel; done takes what rclone made of the configuration file and removes it.
func (d Dest) rclone(ctx context.Context, sub string, rels ...string) (cmd *exec.Cmd, done func(), err error) {
	var conf string
	args := strings.Fields(sub)
	for _, rel := range rels {
		c, target, err := d.remote(rel)
		if err != nil {
			return nil, nil, err
		}
		conf = c
		args = append(args, target)
	}
	if err := os.MkdirAll(d.TmpDir, 0o700); err != nil {
		return nil, nil, err
	}
	f, err := os.CreateTemp(d.TmpDir, "rclone-*.conf") // 0600
	if err != nil {
		return nil, nil, err
	}
	_, werr := f.WriteString(conf)
	if cerr := f.Close(); werr != nil || cerr != nil {
		os.Remove(f.Name())
		return nil, nil, errors.Join(werr, cerr)
	}
	cmd = exec.CommandContext(ctx, "rclone", args...)
	// options through the environment so that RCLONE_* set on the container still apply
	cmd.Env = append(os.Environ(), "RCLONE_CONFIG="+f.Name(), "RCLONE_RETRIES=1", "RCLONE_LOW_LEVEL_RETRIES=10",
		"RCLONE_CONTIMEOUT=30s", "RCLONE_STATS=0")
	// an interrupt lets rclone abort a multipart upload instead of leaving its parts behind
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGINT) }
	cmd.WaitDelay = 20 * time.Second
	return cmd, func() {
		if b, err := os.ReadFile(f.Name()); err == nil {
			d.Keep.took(conf, string(b))
		}
		os.Remove(f.Name())
	}, nil
}

// scrub removes the destination's secrets from an error text.
func (d Dest) scrub(s string) string {
	secrets := append([]string{d.SecretKey, d.AccessKey}, d.Secrets...)
	if d.Kind == "rclone" {
		// the stored configuration and every one rclone left since: a token it replaced is still a secret
		secrets = append(append(secrets, confSecrets(d.RcloneConfig)...), d.Keep.secrets()...)
	}
	// the longest first: a secret that begins with another must not be left with its tail showing
	slices.SortFunc(secrets, func(a, b string) int { return len(b) - len(a) })
	for _, v := range secrets {
		if v != "" {
			s = strings.ReplaceAll(s, v, "***")
		}
	}
	return s
}

func (d Dest) run(ctx context.Context, sub string, rels ...string) ([]byte, error) {
	cmd, done, err := d.rclone(ctx, sub, rels...)
	if err != nil {
		return nil, err
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err = cmd.Run()
	done() // before the error text is made: a token refreshed by this very call is a secret too
	if err != nil {
		return nil, d.fail(ctx, errb.String(), err)
	}
	return out.Bytes(), nil
}

func (d Dest) fail(ctx context.Context, stderr string, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, exec.ErrNotFound) {
		return errors.New("rclone is not installed on this host")
	}
	// rclone's own exit status says the file (4) or its directory (3) is not there: its words do not, a name that
	// does not resolve is "no such host"
	var exit *exec.ExitError
	absent := errors.As(err, &exit) && (exit.ExitCode() == 3 || exit.ExitCode() == 4)
	if l := lastLines(d.scrub(stderr), 3); l != "" {
		err = errors.New(l)
	}
	if absent {
		return absentError{err}
	}
	return err
}

// absentError is a failure of rclone that says the file, or the directory it would be in, is not there.
type absentError struct{ error }

var logPrefix = regexp.MustCompile(`(?m)^\d{4}/\d\d/\d\d \d\d:\d\d:\d\d `)

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(logPrefix.ReplaceAllString(s, "")), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// Upload is a backup being written.
type Upload struct {
	d      Dest
	rel    string
	part   string
	ctx    context.Context
	file   *os.File       // local
	cmd    *exec.Cmd      // rclone rcat
	stdin  io.WriteCloser // its input
	stderr bytes.Buffer
	done   func()
	exited chan error
	n      int64
	limit  int64 // largest file the destination takes, 0 for none
}

// NewPart returns a temporary name for one attempt at writing rel. Every attempt has its own: an uploader that
// outlived a crashed worker can only ever finish the file of the attempt it belonged to.
func NewPart(rel string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return rel + "." + hex.EncodeToString(b) + ".part"
}

// RelOf is the backup name a temporary name made by NewPart was for.
func RelOf(part string) string {
	const tail = len(".0123456789ab.part")
	if len(part) <= tail || !strings.HasSuffix(part, ".part") {
		return ""
	}
	return part[:len(part)-tail]
}

// Begin starts writing rel under its temporary name. The end of the stream is never what gives a file its
// backup name: if this process dies, rclone sees its input close and may finish uploading what it has — as
// its own part, which is not a backup.
func (d Dest) Begin(ctx context.Context, rel, part string) (*Upload, error) {
	u := &Upload{d: d, rel: rel, part: part, ctx: ctx}
	if d.Kind == "local" {
		full := filepath.Join(d.Path, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			return nil, err
		}
		f, err := os.OpenFile(filepath.Join(d.Path, filepath.FromSlash(part)), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
		if err != nil {
			return nil, err
		}
		u.file = f
		return u, nil
	}
	if d.Kind == "s3" {
		u.limit = int64(max(d.ChunkMB, 5)) << 20 * 10000
	}
	cmd, done, err := d.rclone(ctx, "rcat", part)
	if err != nil {
		return nil, err
	}
	cmd.Stderr = &u.stderr
	if u.stdin, err = cmd.StdinPipe(); err != nil {
		done()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		done()
		return nil, d.fail(ctx, "", err)
	}
	u.cmd, u.done, u.exited = cmd, done, make(chan error, 1)
	go func() { u.exited <- cmd.Wait() }()
	return u, nil
}

func (u *Upload) Write(p []byte) (int, error) {
	if u.file != nil {
		return u.file.Write(p)
	}
	if u.n += int64(len(p)); u.limit > 0 && u.n > u.limit {
		return 0, fmt.Errorf("the dump is larger than the maximum size of one file in S3 (%d GiB): raise s3_chunk_mb", u.limit>>30)
	}
	return u.stdin.Write(p)
}

// Commit publishes the file under its name.
func (u *Upload) Commit() error {
	if u.file != nil {
		full := filepath.Join(u.d.Path, filepath.FromSlash(u.rel))
		err := errors.Join(u.file.Sync(), u.file.Close())
		if err == nil {
			err = os.Rename(u.file.Name(), full)
		}
		if err != nil {
			os.Remove(u.file.Name())
			return err
		}
		// the new name must survive a power cut before retention may delete an older backup
		dir, err := os.Open(filepath.Dir(full))
		if err != nil {
			return err
		}
		defer dir.Close()
		return dir.Sync()
	}
	u.stdin.Close() // end of stream: rclone completes the upload
	err := <-u.exited
	u.done()
	bg := context.WithoutCancel(u.ctx)
	if err != nil {
		_ = u.d.Delete(bg, u.part)
		return u.d.fail(u.ctx, u.stderr.String(), err)
	}
	if _, err := u.d.run(u.ctx, "moveto", u.part, u.rel); err != nil {
		// the outcome may be unknown (a timeout after the destination did the move): leave nothing
		_ = u.d.Delete(bg, u.part)
		_ = u.d.Delete(bg, u.rel)
		return err
	}
	return nil
}

// Abort discards the upload. It returns the reason when the upload had already failed by itself (the caller's
// write error is then only its symptom).
func (u *Upload) Abort() error {
	if u.file != nil {
		u.file.Close()
		os.Remove(u.file.Name())
		return nil
	}
	var died, own error
	select {
	case died = <-u.exited: // rclone died before us: that is the real failure
	default:
		// interrupted before the end of the stream: a multipart upload is aborted, never completed
		_ = u.cmd.Process.Signal(syscall.SIGINT)
		select {
		case <-u.exited:
		case <-time.After(20 * time.Second):
			_ = u.cmd.Process.Kill()
			<-u.exited
		}
	}
	u.stdin.Close()
	u.done()
	if died != nil {
		own = u.d.fail(u.ctx, u.stderr.String(), died)
	}
	_ = u.d.Delete(context.WithoutCancel(u.ctx), u.part)
	return own
}

// exists tells whether rel is in an rclone destination.
func (d Dest) exists(ctx context.Context, rel string) (bool, error) {
	out, err := d.run(ctx, "lsjson", rel)
	if err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if errors.As(err, &absentError{}) {
			return false, nil
		}
		return false, err
	}
	var items []json.RawMessage
	_ = json.Unmarshal(out, &items)
	return len(items) > 0, nil
}

// catReader reads the output of rclone cat; the end of that output is the end of the file only if rclone says so.
type catReader struct {
	out    io.ReadCloser
	cmd    *exec.Cmd
	done   func()
	d      Dest
	ctx    context.Context
	stderr bytes.Buffer
	ended  bool
}

func (c *catReader) Read(p []byte) (int, error) {
	n, err := c.out.Read(p)
	if err == io.EOF && !c.ended {
		c.ended = true
		werr := c.cmd.Wait()
		c.done() // before the error text is made, as in run
		if werr != nil {
			return n, c.d.fail(c.ctx, c.stderr.String(), werr)
		}
	}
	return n, err
}

func (c *catReader) Close() error {
	if !c.ended {
		c.ended = true
		c.out.Close()
		_ = c.cmd.Process.Kill()
		_ = c.cmd.Wait()
		c.done()
	}
	return nil
}

// Open streams rel out of the destination; ErrNotFound when it is not there.
func (d Dest) Open(ctx context.Context, rel string) (io.ReadCloser, error) {
	if d.Kind == "local" {
		f, err := os.Open(filepath.Join(d.Path, filepath.FromSlash(rel)))
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotFound
		}
		return f, err
	}
	if ok, err := d.exists(ctx, rel); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrNotFound
	}
	cmd, done, err := d.rclone(ctx, "cat", rel)
	if err != nil {
		return nil, err
	}
	c := &catReader{cmd: cmd, done: done, d: d, ctx: ctx}
	cmd.Stderr = &c.stderr
	if c.out, err = cmd.StdoutPipe(); err != nil {
		done()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		done()
		return nil, d.fail(ctx, "", err)
	}
	return c, nil
}

// Delete removes rel; a file already gone is not an error.
func (d Dest) Delete(ctx context.Context, rel string) error {
	if d.Kind == "local" {
		err := os.Remove(filepath.Join(d.Path, filepath.FromSlash(rel)))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if _, err := d.run(ctx, "deletefile", rel); err != nil {
		if ok, xerr := d.exists(ctx, rel); xerr == nil && !ok {
			return nil
		}
		return err
	}
	return nil
}

// Check refuses an rclone remote that cannot take a stream (rclone would stage the whole file on local disk)
// or cannot move a file on the server side (publishing would download and upload it again).
func (d Dest) Check(ctx context.Context) error {
	if d.Kind == "local" {
		return nil
	}
	out, err := d.run(ctx, "backend features", "")
	if err != nil {
		return err
	}
	var f struct {
		Features struct{ PutStream, Move, Copy bool }
	}
	if err := json.Unmarshal(out, &f); err != nil {
		return errors.New("could not read the capabilities of the remote")
	}
	if !f.Features.PutStream {
		return errors.New("this remote cannot receive a stream: rclone would stage every backup on the platform's disk")
	}
	if !f.Features.Move && !f.Features.Copy {
		return errors.New("this remote cannot move a file on the server side")
	}
	return nil
}

// Probe writes, reads back and deletes a small file.
func (d Dest) Probe(ctx context.Context) error {
	if err := d.Check(ctx); err != nil {
		return err
	}
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	rel, want := ".webbackup-probe-"+hex.EncodeToString(b), []byte("go-webbackup probe\n")
	u, err := d.Begin(ctx, rel, NewPart(rel))
	if err != nil {
		return err
	}
	if _, err := u.Write(want); err != nil {
		if aerr := u.Abort(); aerr != nil {
			return aerr
		}
		return err
	}
	if err := u.Commit(); err != nil {
		return err
	}
	defer d.Delete(context.WithoutCancel(ctx), rel)
	r, err := d.Open(ctx, rel)
	if err != nil {
		return fmt.Errorf("the probe file was written but cannot be read back: %w", err)
	}
	got, err := io.ReadAll(r)
	r.Close()
	if err != nil || !bytes.Equal(got, want) {
		return errors.New("the probe file read back differs from what was written")
	}
	return d.Delete(ctx, rel)
}
