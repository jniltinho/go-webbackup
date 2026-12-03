// Package database opens the application's SQLite file.
package database

import (
	"os"
	"path/filepath"
	"syscall"

	"github.com/libtnb/sqlite" // GORM dialect over modernc.org/sqlite: pure Go, no C compiler
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"go-webbackup/internal/model"
)

// Open creates or upgrades the schema. WAL and a busy timeout let the web process and the worker write together.
func Open(path string) (*gorm.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	// the web process and the worker may start together: the schema is created by one of them at a time
	unlock, err := Lock(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer unlock()
	dsn := "file:" + path + "?_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)&_pragma=foreign_keys(1)&_txlock=immediate"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	_ = os.Chmod(path, 0o600) // a database created by an older version was readable by others
	// one connection: SQLite has a single writer anyway, and it keeps every transaction strictly serial
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(model.All()...); err != nil {
		return nil, err
	}
	// a job never has two runs queued or running, whichever process starts them
	if err := db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS runs_one_active ON runs(job_id) WHERE status IN ('queued','running')").Error; err != nil {
		return nil, err
	}
	return db, nil
}

// Lock takes an exclusive lock on dir (start-up work shared by the two processes) and returns its release.
func Lock(dir string) (func(), error) {
	f, err := os.OpenFile(filepath.Join(dir, ".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil
}
