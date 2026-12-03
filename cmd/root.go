// Package cmd is the command line of go-webbackup.
package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/spf13/cobra"

	"go-webbackup/internal/config"
	"go-webbackup/internal/database"
	"go-webbackup/internal/model"
	"go-webbackup/internal/secret"
	"go-webbackup/internal/service"
)

var configFile string

var root = &cobra.Command{
	Use:           "go-webbackup",
	Short:         "Web console that backs up MySQL/MariaDB and PostgreSQL servers",
	SilenceUsage:  true,
	SilenceErrors: true,
}

// Execute runs the command line.
func Execute() {
	root.PersistentFlags().StringVarP(&configFile, "config", "c", "", "configuration file (TOML); GO_WEBBACKUP_* variables override it")
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// open loads the configuration, the database and the secret key. proc names the process ("web", "worker", "cli").
func open(proc string) (*service.Service, config.Config, error) {
	syscall.Umask(0o077) // the database, its key and the local backups are for this account only
	path := configFile
	if path == "" {
		path = os.Getenv("GO_WEBBACKUP_CONFIG")
	}
	cfg, err := config.Load(path)
	if err != nil {
		return nil, cfg, err
	}
	db, err := database.Open(cfg.DBPath())
	if err != nil {
		return nil, cfg, fmt.Errorf("database %s: %w", cfg.DBPath(), err)
	}
	// the key is created by whichever process comes first, and never when secrets already depend on a lost one
	unlock, err := database.Lock(cfg.DataDir)
	if err != nil {
		return nil, cfg, err
	}
	defer unlock()
	var secrets int64
	for _, q := range []string{
		"SELECT COUNT(*) FROM servers WHERE length(db_password) > 0 OR length(ssh_password) > 0 OR length(ssh_key) > 0",
		"SELECT COUNT(*) FROM storages WHERE length(secret_key) > 0 OR length(rclone_config) > 0",
		"SELECT COUNT(*) FROM settings WHERE length(secret) > 0",
	} {
		var n int64
		db.Raw(q).Scan(&n)
		secrets += n
	}
	box, err := secret.Load(cfg.SecretKeyFile, secrets == 0)
	if err != nil {
		return nil, cfg, err
	}
	// a key that exists but is not the one the secrets were sealed with must stop the start, not fail later
	var st model.Setting
	if db.Where("length(secret) > 0").First(&st).Error == nil {
		if _, err := box.Open(st.Secret); err != nil {
			return nil, cfg, fmt.Errorf("secret key %s does not open the secrets in the database", cfg.SecretKeyFile)
		}
	}
	s := service.New(db, box, cfg, proc)
	// short-lived private files of this process (rclone configurations); leftovers of a killed run go now
	tmp := filepath.Join(cfg.TmpDir(), proc)
	_ = os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return nil, cfg, err
	}
	return s, cfg, nil
}
