package service

import (
	"errors"
	"gorm.io/gorm"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go-webbackup/internal/config"
	"go-webbackup/internal/database"
	"go-webbackup/internal/model"
	"go-webbackup/internal/secret"
	"go-webbackup/internal/storage"
)

// the one thing the service asks of rclone outside a transfer; every call is recorded with its arguments
const fakeRclone = `#!/bin/sh
echo "$*" >> "$FAKE_DIR/args"
[ "$1 $2" = "config providers" ] && [ -z "$FAKE_BROKEN" ] && exec cat "$FAKE_DIR/providers.json"
exit 1
`

func newService(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	fx, err := os.ReadFile("../storage/testdata/providers.json")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "providers.json"), fx, 0o644)
	os.WriteFile(filepath.Join(dir, "rclone"), []byte(fakeRclone), 0o755)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("FAKE_DIR", dir)
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	cfg.DataDir, cfg.SecretKeyFile = dir, filepath.Join(dir, "k")
	db, err := database.Open(cfg.DBPath())
	if err != nil {
		t.Fatal(err)
	}
	box, err := secret.Load(cfg.SecretKeyFile, true)
	if err != nil {
		t.Fatal(err)
	}
	return New(db, box, cfg, "web")
}

func (s *Service) storedConf(t *testing.T, id uint) string {
	t.Helper()
	m, err := s.storage(id)
	if err != nil {
		t.Fatal(err)
	}
	conf, err := s.Box.Open(m.RcloneConfig)
	if err != nil {
		t.Fatal(err)
	}
	return conf
}

func fields(err error) string {
	var e *Error
	if !errors.As(err, &e) {
		return ""
	}
	names := slices.Sorted(maps.Keys(e.Errors))
	return strings.Join(names, ",")
}

func TestProviderDestination(t *testing.T) {
	s := newService(t)
	sftp := func(opts map[string]string) StorageInput {
		return StorageInput{Name: "offsite", Kind: "rclone", RcloneProvider: "sftp", RcloneOptions: opts, Path: "/backups/db/"}
	}

	v, err := s.SaveStorage(0, sftp(map[string]string{"host": " backup.example.com ", "pass": "s3cret PW ", "port": "22", "key_use_agent": "false"}))
	if err != nil {
		t.Fatal(err)
	}
	if v.RcloneProvider != "sftp" || v.Path != "backups/db" || len(v.RcloneOptions) != 1 || v.RcloneOptions["host"] != "backup.example.com" ||
		strings.Join(v.RcloneSecrets, ",") != "pass" {
		t.Fatalf("view: %+v", v)
	}
	// the password is stored obscured, blanks and all; defaults are not written
	conf := storage.Section(s.storedConf(t, v.ID))
	pass := conf["pass"]
	if len(conf) != 3 || conf["type"] != "sftp" || conf["host"] != "backup.example.com" || storage.Reveal(pass) != "s3cret PW " {
		t.Fatalf("stored: %q", conf)
	}
	if args, _ := os.ReadFile(filepath.Join(s.Cfg.DataDir, "args")); strings.TrimSpace(string(args)) != "config providers" {
		t.Fatalf("rclone was called with more than the catalog request: %s", args)
	}
	// both forms of the password are taken out of what rclone may say
	m, _ := s.storage(v.ID)
	if d, err := s.dest(m); err != nil || !slices.Contains(d.Secrets, pass) || !slices.Contains(d.Secrets, "s3cret PW ") {
		t.Fatalf("secrets of the destination: %v %q", err, d.Secrets)
	}

	// an empty secret keeps the stored one; the other options are replaced by what the form sends
	v, err = s.SaveStorage(v.ID, sftp(map[string]string{"host": "new.example.com", "pass": "", "known_hosts_file": "/data/known_hosts"}))
	if err != nil {
		t.Fatal(err)
	}
	if conf := s.storedConf(t, v.ID); conf != "[dst]\ntype = sftp\nhost = new.example.com\nknown_hosts_file = /data/known_hosts\npass = "+pass+"\n" {
		t.Fatalf("after the edit: %q", conf)
	}
	v, _ = s.SaveStorage(v.ID, sftp(map[string]string{"host": "new.example.com"}))
	if conf := s.storedConf(t, v.ID); strings.Contains(conf, "known_hosts") || !strings.Contains(conf, "pass = "+pass) {
		t.Fatalf("a dropped option stayed, or the secret went with it: %q", conf)
	}

	koofr := func(provider string) StorageInput {
		return StorageInput{Name: "k", Kind: "rclone", RcloneProvider: "koofr", RcloneOptions: map[string]string{"provider": provider, "user": "u"}}
	}
	for want, in := range map[string]StorageInput{
		"rclone_options.bogus":            sftp(map[string]string{"host": "h", "bogus": "1"}),
		"rclone_options.ssh":              sftp(map[string]string{"host": "h", "ssh": "/bin/evil"}),
		"rclone_options.host":             sftp(map[string]string{"user": "u"}),
		"rclone_options.user":             sftp(map[string]string{"host": "h", "user": "a\nssh = /bin/evil"}),
		"rclone_options.key_use_agent":    sftp(map[string]string{"host": "h", "key_use_agent": "yes"}),
		"rclone_options.known_hosts_file": sftp(map[string]string{"host": "h", "known_hosts_file": "\"/data/kh"}),
		"rclone_options.provider":         koofr("mine"),
		"rclone_provider":                 {Name: "k", Kind: "rclone", RcloneProvider: "crypt", RcloneOptions: map[string]string{"remote": "x:"}},
	} {
		if _, err := s.SaveStorage(v.ID, in); fields(err) != want {
			t.Errorf("want a refusal on %s, got %q (%v)", want, fields(err), err)
		}
	}
	// a value that embeds an option running a program is refused by the validator of the built text
	// a line break at an end of a value is a line break too
	for _, host := range []string{"backup.example.com\n", "\r\nbackup.example.com"} {
		if _, err := s.SaveStorage(v.ID, sftp(map[string]string{"host": host})); fields(err) != "rclone_options.host" {
			t.Errorf("the host %q: %v", host, err)
		}
	}
	if _, err := s.SaveStorage(v.ID, sftp(map[string]string{"host": ":sftp,ssh='/bin/evil':x"})); fields(err) != "rclone_provider" {
		t.Errorf("inline command option: %v", err)
	}

	// another provider: nothing of the previous one is kept
	drive := StorageInput{Name: "offsite", Kind: "rclone", RcloneProvider: "drive", Path: "backups",
		RcloneOptions: map[string]string{"scope": "drive.file", "token": `{"access_token":"A1","refresh_token":"R1"}`}}
	v, err = s.SaveStorage(v.ID, drive)
	if err != nil {
		t.Fatal(err)
	}
	if conf := s.storedConf(t, v.ID); strings.Contains(conf, "pass") || strings.Contains(conf, "host") ||
		v.RcloneOptions["scope"] != "drive.file" || strings.Join(v.RcloneSecrets, ",") != "token" {
		t.Fatalf("provider changed: %q %+v", conf, v)
	}

	// rclone refreshed the token during an operation: stored, and again on the next refresh of the same operation
	m, _ = s.storage(v.ID)
	d, err := s.dest(m)
	if err != nil || d.Keep == nil || len(d.Secrets) != 1 {
		t.Fatalf("dest: %v %+v", err, d)
	}
	d.Keep.Save("[dst]\ntype = drive\nscope = drive.file\ntoken = T2\n")
	d.Keep.Save("[dst]\ntype = drive\nscope = drive.file\ntoken = T3\n")
	if conf := s.storedConf(t, v.ID); !strings.Contains(conf, "token = T3") {
		t.Fatalf("refresh not stored: %q", conf)
	}
	// the administrator saves a new token meanwhile: a later refresh of the old operation does not undo it
	drive.RcloneOptions["token"] = "ADMIN"
	if _, err := s.SaveStorage(v.ID, drive); err != nil {
		t.Fatal(err)
	}
	d.Keep.Save("[dst]\ntype = drive\nscope = drive.file\ntoken = T4\n")
	if conf := s.storedConf(t, v.ID); !strings.Contains(conf, "token = ADMIN") {
		t.Fatalf("a stale refresh overwrote an edit: %q", conf)
	}

	// a refresh lands between an edit's reading and its writing: that write changes nothing, and the edit made
	// again keeps the new token
	landed := false
	s.DB.Callback().Query().After("gorm:query").Register("test:refresh", func(tx *gorm.DB) {
		if _, ok := tx.Statement.Dest.(*model.Storage); ok && !landed {
			landed = true
			tx.Session(&gorm.Session{NewDB: true}).Model(&model.Storage{}).Where("id = ?", v.ID).
				Update("rclone_config", s.Box.Seal("[dst]\ntype = drive\nscope = drive.file\ntoken = LANDED\n"))
		}
	})
	defer s.DB.Callback().Query().Remove("test:refresh")
	delete(drive.RcloneOptions, "token")
	if _, err := s.SaveStorage(v.ID, drive); err != nil || !landed || !strings.Contains(s.storedConf(t, v.ID), "token = LANDED") {
		t.Fatalf("edit after a refresh: %v %q", err, s.storedConf(t, v.ID))
	}

	// another edit moves the destination, and a backup is stored there, between this edit's reading and its
	// writing: this edit, which still carries the old path, is made again and refused
	var e *Error
	moved := false
	s.DB.Callback().Query().After("gorm:query").Register("test:move", func(tx *gorm.DB) {
		if _, ok := tx.Statement.Dest.(*model.Storage); ok && !moved {
			moved = true
			db := tx.Session(&gorm.Session{NewDB: true})
			db.Model(&model.Storage{}).Where("id = ?", v.ID).Update("path", "moved")
			db.Create(&model.Backup{StorageID: v.ID, Status: "stored", Path: "moved/x"})
		}
	})
	if _, err := s.SaveStorage(v.ID, drive); !moved || !errors.As(err, &e) || e.Status != 409 {
		t.Fatalf("a stale edit moved a destination back: %v", err)
	}
	s.DB.Callback().Query().Remove("test:move")
	s.DB.Where("storage_id = ?", v.ID).Delete(&model.Backup{})
	s.DB.Model(&model.Storage{}).Where("id = ?", v.ID).Update("path", drive.Path)

	// a run queued on a job of this destination freezes it as stored backups do
	job := model.Job{Name: "j", StorageID: v.ID}
	s.DB.Create(&job)
	run := model.Run{JobID: job.ID, Status: model.StatusQueued}
	s.DB.Create(&run)
	drive.Path = "elsewhere"
	if _, err := s.SaveStorage(v.ID, drive); !errors.As(err, &e) || e.Status != 409 || !strings.Contains(e.Error(), "run is writing") {
		t.Fatalf("path changed under a queued run: %v", err)
	}
	drive.Path = "backups"
	s.DB.Delete(&run)
	s.DB.Delete(&job)

	// an option the installed rclone no longer describes: kept through an edit, named, never shown
	m, _ = s.storage(v.ID)
	s.DB.Model(m).Update("rclone_config", s.Box.Seal(s.storedConf(t, v.ID)+"gone_in_this_release = keep-me\n"))
	v, err = s.SaveStorage(v.ID, drive)
	if err != nil || !strings.Contains(s.storedConf(t, v.ID), "gone_in_this_release = keep-me") ||
		strings.Join(v.RcloneSecrets, ",") != "gone_in_this_release,token" || len(v.RcloneOptions) != 1 {
		t.Fatalf("unknown stored option: %v %+v", err, v)
	}
	// what the view withholds is taken out of rclone's errors as well: the value of an option rclone no longer
	// describes, and its clear text when it was an obscured password
	old := *m
	old.RcloneConfig = s.Box.Seal(s.storedConf(t, v.ID) + "old_pw = " + storage.Obscure("old clear") + "\n")
	if d, err := s.dest(&old); err != nil || !slices.Contains(d.Secrets, "keep-me") || !slices.Contains(d.Secrets, "old clear") {
		t.Fatalf("secrets of unknown options: %v %q", err, d.Secrets)
	}

	// with backups stored the provider, the path and every option that is not a secret are frozen; credentials are not
	s.DB.Create(&model.Backup{StorageID: v.ID, Status: "stored", Path: "x"})
	if _, err := s.SaveStorage(v.ID, sftp(map[string]string{"host": "h"})); !errors.As(err, &e) || e.Status != 409 {
		t.Fatalf("provider changed under stored backups: %v", err)
	}
	drive.Path = "elsewhere"
	if _, err := s.SaveStorage(v.ID, drive); !errors.As(err, &e) || e.Status != 409 {
		t.Fatalf("path changed under stored backups: %v", err)
	}
	drive.Path, drive.RcloneOptions["scope"] = "backups", "drive"
	if _, err := s.SaveStorage(v.ID, drive); !errors.As(err, &e) || e.Status != 409 {
		t.Fatalf("an option changed under stored backups: %v", err)
	}
	drive.RcloneOptions["scope"], drive.RcloneOptions["token"] = "drive.file", "ROTATED"
	if _, err := s.SaveStorage(v.ID, drive); err != nil || !strings.Contains(s.storedConf(t, v.ID), "token = ROTATED") {
		t.Fatalf("credentials under stored backups: %v", err)
	}

	// without the catalog a provider destination shows no option, and is not saved blind
	m, _ = s.storage(v.ID)
	s.catalog.list = nil
	t.Setenv("FAKE_BROKEN", "1")
	if v := s.storageView(*m); len(v.RcloneOptions) != 0 || len(v.RcloneSecrets) != 3 || !v.RcloneWithheld {
		t.Fatalf("view without the catalog: %+v", v)
	}
	if _, err := s.SaveStorage(v.ID, drive); fields(err) != "rclone_provider" {
		t.Fatalf("save without the catalog: %v", err)
	}
	// and every stored value is then a secret for rclone's errors, the ones the catalog would have shown too
	if d, err := s.dest(m); err != nil || !slices.Contains(d.Secrets, "drive.file") || !slices.Contains(d.Secrets, "keep-me") {
		t.Fatalf("secrets without the catalog: %v %q", err, d.Secrets)
	}
	t.Setenv("FAKE_BROKEN", "")

	// a hand-written configuration is what it was
	c, err := s.SaveStorage(0, StorageInput{Name: "custom", Kind: "rclone", RcloneConfig: "[x]\ntype = sftp\nhost = h\n", Path: "p"})
	if err != nil || c.RcloneProvider != "" || c.RcloneOptions != nil || !c.HasRcloneConfig {
		t.Fatalf("custom: %v %+v", err, c)
	}
	// a destination older than the provider column has NULL in it: still editable
	s.DB.Exec("UPDATE storages SET rclone_provider = NULL WHERE id = ?", c.ID)
	if r, err := s.SaveStorage(c.ID, StorageInput{Name: "custom-renamed", Kind: "rclone", Path: "p"}); err != nil || r.Name != "custom-renamed" {
		t.Fatalf("edit of a row from before the provider column: %v", err)
	}
}
