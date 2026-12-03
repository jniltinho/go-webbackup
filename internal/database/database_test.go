package database

import (
	"path/filepath"
	"testing"

	"go-webbackup/internal/model"
)

func TestOpenCreatesSchema(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "sub", "w.db"))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range model.All() {
		if !db.Migrator().HasTable(m) {
			t.Fatalf("missing table for %T", m)
		}
	}
	j := model.Job{Name: "j", Scope: "selected", Databases: []string{"a", "b"}}
	if err := db.Create(&j).Error; err != nil {
		t.Fatal(err)
	}
	var got model.Job
	db.First(&got, j.ID)
	if len(got.Databases) != 2 {
		t.Fatalf("json list: %+v", got.Databases)
	}
}
