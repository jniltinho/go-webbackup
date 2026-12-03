package service

import (
	"testing"

	"go-webbackup/internal/model"
)

func TestJobProgress(t *testing.T) {
	s := newService(t)
	job := model.Job{Name: "j"}
	s.DB.Create(&job)
	run := model.Run{JobID: job.ID, Status: model.StatusRunning}
	s.DB.Create(&run)
	for _, it := range []model.RunItem{
		{Database: "a", Status: model.StatusSuccess, Bytes: 10},
		{Database: "b", Status: model.StatusFailed},
		{Database: "c", Status: model.StatusRunning, Bytes: 5},
		{Database: "d", Status: model.StatusPending},
	} {
		it.RunID = run.ID
		s.DB.Create(&it)
	}
	v := s.Jobs()[0]
	if !v.Active || v.Progress == nil || *v.Progress != (RunProgress{Done: 2, Total: 4, Current: "c", Bytes: 15}) {
		t.Fatalf("progress of a running job: %+v", v.Progress)
	}
	// a job at rest carries none
	s.DB.Model(&run).Update("status", model.StatusSuccess)
	if v := s.Jobs()[0]; v.Active || v.Progress != nil {
		t.Fatalf("a finished run still shows progress: %+v", v.Progress)
	}
}
