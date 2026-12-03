package service

import (
	"testing"

	"go-webbackup/internal/model"
)

func TestSettings(t *testing.T) {
	s := newService(t)
	got := s.Settings()
	if got.AppName != "go-webbackup" || got.SessionHours != s.Cfg.SessionHours || got.S3ChunkMB != s.Cfg.S3ChunkMB {
		t.Fatalf("defaults: %+v", got)
	}
	bad := Settings{AppName: " ", AppTitle: "two\nlines", SessionHours: 0, RunTimeoutHours: 721, LogRetentionDays: -1, S3ChunkMB: 4}
	if err := s.SaveSettings(bad); fields(err) != "app_name,app_title,log_retention_days,run_timeout_hours,s3_chunk_mb,session_hours" {
		t.Fatalf("refusals: %v", fields(err))
	}
	want := Settings{AppName: "Backups ACME", AppTitle: "Cópias de segurança", SessionHours: 2, RunTimeoutHours: 6, LogRetentionDays: 0, S3ChunkMB: 16}
	in := want
	in.AppName = "  Backups ACME "
	if err := s.SaveSettings(in); err != nil || s.Settings() != want {
		t.Fatalf("saved: %v %+v", err, s.Settings())
	}
	// what was saved is what the platform uses: here the part size of an S3 upload
	if d, err := s.dest(&model.Storage{Kind: "s3"}); err != nil || d.ChunkMB != 16 {
		t.Fatalf("the saved part size is not used: %v %d", err, d.ChunkMB)
	}
}
