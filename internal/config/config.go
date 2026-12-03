// Package config loads the configuration from a TOML file and GO_WEBBACKUP_* environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
)

// Config is the whole configuration; the environment overrides the file.
type Config struct {
	Addr              string `toml:"addr"`
	DataDir           string `toml:"data_dir"`
	RedisAddr         string `toml:"redis_addr"`
	RedisPassword     string `toml:"redis_password"`
	SecretKeyFile     string `toml:"secret_key_file"`
	Timezone          string `toml:"timezone"`
	SessionHours      int    `toml:"session_hours"`
	WorkerConcurrency int    `toml:"worker_concurrency"`
	RunTimeoutHours   int    `toml:"run_timeout_hours"`
	LogRetentionDays  int    `toml:"log_retention_days"`
	// S3ChunkMB is the part size of an S3 upload; one file can be at most 10 000 parts (625 GiB at 64).
	S3ChunkMB int `toml:"s3_chunk_mb"`
	// AdminPassword is the first administrator's password (first start only); empty generates one.
	AdminPassword string `toml:"admin_password"`
	// SecureCookie marks the session cookie Secure when a reverse proxy terminates HTTPS in front of the
	// console (it is always Secure when the console serves HTTPS itself).
	SecureCookie bool `toml:"secure_cookie"`
	// TLSMode: "off" (plain HTTP), "self-signed" (a certificate generated on first start and kept in the data
	// directory) or "cert" (TLSCertFile and TLSKeyFile, a certificate issued for the console's name).
	TLSMode     string `toml:"tls_mode"`
	TLSCertFile string `toml:"tls_cert_file"`
	TLSKeyFile  string `toml:"tls_key_file"`
	// TLSHosts are extra names or addresses put in the self-signed certificate (comma separated).
	TLSHosts string `toml:"tls_hosts"`
}

// Load reads path (optional when empty or missing by default) and applies the environment.
func Load(path string) (Config, error) {
	c := Config{
		Addr: "127.0.0.1:8080", DataDir: "data", RedisAddr: "127.0.0.1:6379", Timezone: "Local",
		SessionHours: 12, WorkerConcurrency: 2, RunTimeoutHours: 24, LogRetentionDays: 180, TLSMode: "off", S3ChunkMB: 64,
	}
	if path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return c, err
		}
		d := toml.NewDecoder(strings.NewReader(string(b))).DisallowUnknownFields()
		if err := d.Decode(&c); err != nil {
			var sm *toml.StrictMissingError
			if errors.As(err, &sm) {
				return c, fmt.Errorf("%s: unknown key\n%s", path, sm.String())
			}
			return c, fmt.Errorf("%s: %w", path, err)
		}
	}
	str := func(name string, p *string) {
		if v, ok := os.LookupEnv("GO_WEBBACKUP_" + name); ok {
			*p = v
		}
	}
	var envErr error
	num := func(name string, p *int) {
		if v, ok := os.LookupEnv("GO_WEBBACKUP_" + name); ok {
			n, err := strconv.Atoi(v)
			if err != nil {
				envErr = fmt.Errorf("GO_WEBBACKUP_%s: %q is not a number", name, v)
			}
			*p = n
		}
	}
	str("ADDR", &c.Addr)
	str("DATA_DIR", &c.DataDir)
	str("REDIS_ADDR", &c.RedisAddr)
	str("REDIS_PASSWORD", &c.RedisPassword)
	str("SECRET_KEY_FILE", &c.SecretKeyFile)
	str("TIMEZONE", &c.Timezone)
	str("ADMIN_PASSWORD", &c.AdminPassword)
	str("TLS_MODE", &c.TLSMode)
	str("TLS_CERT_FILE", &c.TLSCertFile)
	str("TLS_KEY_FILE", &c.TLSKeyFile)
	str("TLS_HOSTS", &c.TLSHosts)
	num("SESSION_HOURS", &c.SessionHours)
	num("WORKER_CONCURRENCY", &c.WorkerConcurrency)
	num("RUN_TIMEOUT_HOURS", &c.RunTimeoutHours)
	num("LOG_RETENTION_DAYS", &c.LogRetentionDays)
	num("S3_CHUNK_MB", &c.S3ChunkMB)
	if v, ok := os.LookupEnv("GO_WEBBACKUP_SECURE_COOKIE"); ok {
		c.SecureCookie = v == "1" || strings.EqualFold(v, "true")
	}
	if envErr != nil {
		return c, envErr
	}
	if c.SecretKeyFile == "" {
		c.SecretKeyFile = filepath.Join(c.DataDir, "webbackup.key")
	}
	if c.SessionHours < 1 || c.WorkerConcurrency < 1 || c.RunTimeoutHours < 1 || c.LogRetentionDays < 0 {
		return c, errors.New("session_hours, worker_concurrency and run_timeout_hours must be at least 1, log_retention_days at least 0")
	}
	if c.S3ChunkMB < 5 || c.S3ChunkMB > 5120 {
		return c, errors.New("s3_chunk_mb must be between 5 and 5120")
	}
	switch c.TLSMode {
	case "off", "self-signed":
	case "cert":
		if c.TLSCertFile == "" || c.TLSKeyFile == "" {
			return c, errors.New("tls_mode \"cert\" needs tls_cert_file and tls_key_file")
		}
	default:
		return c, fmt.Errorf("tls_mode: %q is not off, self-signed or cert", c.TLSMode)
	}
	if c.TLSMode != "off" {
		c.SecureCookie = true
	}
	if _, err := c.Location(); err != nil {
		return c, fmt.Errorf("timezone: %w", err)
	}
	return c, nil
}

// Location is the time zone schedules and file names are evaluated in.
func (c Config) Location() (*time.Location, error) {
	if c.Timezone == "" || c.Timezone == "Local" {
		return time.Local, nil
	}
	return time.LoadLocation(c.Timezone)
}

// TmpDir holds short-lived private files (rclone configurations).
func (c Config) TmpDir() string { return filepath.Join(c.DataDir, "tmp") }

// DBPath is the SQLite file of the application.
func (c Config) DBPath() string { return filepath.Join(c.DataDir, "webbackup.db") }
