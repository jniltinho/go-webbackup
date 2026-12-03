package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"gorm.io/gorm"

	"go-webbackup/internal/engine"
	"go-webbackup/internal/model"
	"go-webbackup/internal/storage"
)

// GlobalsItem is the run item of a PostgreSQL server's roles and tablespaces.
const GlobalsItem = "(globals)"

var active = []string{model.StatusQueued, model.StatusRunning}

var unsafePath = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// safe makes one path component out of a server or database name: nothing in it can leave its directory.
func safe(name string) string {
	s := unsafePath.ReplaceAllString(name, "_")
	if strings.Trim(s, ".") == "" {
		return "_"
	}
	return s
}

// StartRun queues a run of a job. The run is committed first — the unique index on active runs refuses a second
// one, whichever process asks — and only then handed to the queue.
func (s *Service) StartRun(jobID uint, trigger, by string) (*model.Run, error) {
	job, err := s.job(jobID)
	if err != nil {
		return nil, err
	}
	run := model.Run{JobID: job.ID, JobName: job.Name, Trigger: trigger, Status: model.StatusQueued, CreatedBy: by, CreatedAt: time.Now()}
	s.DB.Model(&model.Server{}).Where("id = ?", job.ServerID).Pluck("name", &run.ServerName)
	if err := s.DB.Create(&run).Error; err != nil {
		if unique(err) {
			return nil, Conflict("this job already has a run queued or running")
		}
		return nil, err
	}
	if s.Queue == nil {
		err = errors.New("no queue")
	} else {
		err = s.Queue.EnqueueRun(run.ID, time.Duration(s.Settings().RunTimeoutHours)*time.Hour)
	}
	if err != nil {
		s.DB.Model(&run).Updates(map[string]any{"status": model.StatusFailed, "error": "could not queue the run: " + err.Error(), "finished_at": time.Now()})
		return nil, Failed("could not queue the run: " + err.Error())
	}
	return &run, nil
}

// TriggerScheduled is the schedule firing for a job. The job is read again: a trigger queued before the job was
// disabled, deleted or given another schedule does nothing. An overlap is a skip, never a later run.
func (s *Service) TriggerScheduled(jobID uint, cronSpec string) {
	job, err := s.job(jobID)
	if err != nil || !job.Enabled || job.Cron == "" || job.Cron != cronSpec {
		return
	}
	run, err := s.StartRun(jobID, "schedule", "scheduler")
	var se *Error
	switch {
	case err == nil:
		s.System("info", "schedule.run", job.Name, fmt.Sprintf("run #%d queued", run.ID))
	case errors.As(err, &se) && se.Status == 409:
		s.System("warn", "schedule.skip", job.Name, "the previous run is still queued or running")
	default:
		s.System("error", "schedule.run", job.Name, err.Error())
	}
}

// CancelRun asks a queued or running run to stop. The request is stored first, so the worker honours it even if
// it takes the task at this very moment.
func (s *Service) CancelRun(id uint) (*model.Run, error) {
	var run model.Run
	if err := s.DB.Omit("log").First(&run, id).Error; err != nil {
		return nil, NotFound("run")
	}
	if !oneOf(run.Status, active...) {
		return &run, Conflict("this run already ended")
	}
	s.DB.Model(&run).Update("cancel_requested", true)
	if s.Queue != nil {
		_ = s.Queue.CancelRun(id)
		if alive, err := s.Queue.RunTaskAlive(id); err == nil && !alive {
			s.finish(&run, model.StatusCancelled, "cancelled before it started")
		}
	}
	return &run, nil
}

// Reconcile ends as failed the runs that no task will ever execute (a process died between the commit and the
// queue, or the task used all its attempts).
func (s *Service) Reconcile() {
	if s.Queue == nil {
		return
	}
	var runs []model.Run
	s.DB.Omit("log").Where("status IN ? AND created_at < ?", active, time.Now().Add(-2*time.Minute)).Find(&runs)
	for i := range runs {
		if alive, err := s.Queue.RunTaskAlive(runs[i].ID); err != nil || alive {
			continue
		}
		s.finish(&runs[i], model.StatusFailed, "interrupted: no task was left to execute this run")
		s.System("error", "run.interrupted", runs[i].JobName, fmt.Sprintf("run #%d marked failed", runs[i].ID))
	}
}

func (s *Service) logf(runID uint, format string, args ...any) {
	line := time.Now().In(s.Loc).Format("2006-01-02 15:04:05") + "  " + fmt.Sprintf(format, args...) + "\n"
	s.DB.Exec("UPDATE runs SET log = log || ? WHERE id = ?", line, runID)
}

// finish closes a run: unfinished items take the run's fate, counters are recomputed.
func (s *Service) finish(run *model.Run, status, reason string) {
	now := time.Now()
	itemStatus := model.StatusFailed
	if status == model.StatusCancelled {
		itemStatus = model.StatusCancelled
	}
	s.DB.Model(&model.RunItem{}).Where("run_id = ? AND status IN ?", run.ID, []string{model.StatusPending, model.StatusRunning}).
		Updates(map[string]any{"status": itemStatus, "error": reason, "finished_at": now})
	var ok, fail, bytes int64
	s.DB.Model(&model.RunItem{}).Where("run_id = ? AND status = ?", run.ID, model.StatusSuccess).Count(&ok)
	s.DB.Model(&model.RunItem{}).Where("run_id = ? AND status = ?", run.ID, model.StatusFailed).Count(&fail)
	s.DB.Model(&model.RunItem{}).Where("run_id = ? AND status = ?", run.ID, model.StatusSuccess).Select("COALESCE(SUM(bytes),0)").Scan(&bytes)
	if status == "" { // decided by the databases
		switch {
		case ok > 0 && fail == 0:
			status = model.StatusSuccess
		case ok > 0:
			status = model.StatusPartial
		default:
			status = model.StatusFailed
		}
	}
	run.Status, run.Error, run.OKCount, run.FailCount, run.Bytes, run.FinishedAt = status, reason, int(ok), int(fail), bytes, &now
	s.DB.Model(run).Select("status", "error", "ok_count", "fail_count", "bytes", "finished_at").Updates(run)
	s.sweep(run)
	s.logf(run.ID, "END %s: %d stored, %d failed, %s%s", strings.ToUpper(status), ok, fail, human(bytes), map[bool]string{true: " — " + reason}[reason != ""])
}

// sweep removes from the destination what the databases that were not stored may have left: the temporary file
// of an interrupted upload, or a file published just before a crash and never catalogued.
func (s *Service) sweep(run *model.Run) {
	var left []model.RunItem
	s.DB.Where("run_id = ? AND (parts <> '' OR (status <> ? AND path <> ''))", run.ID, model.StatusSuccess).Find(&left)
	if len(left) == 0 {
		return
	}
	job, err := s.job(run.JobID)
	if err != nil {
		return
	}
	st, err := s.storage(job.StorageID)
	if err != nil {
		return
	}
	d, err := s.dest(st)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	for _, it := range left {
		// every attempt had its own temporary and final name: all go, except the file that was catalogued
		var ps []string
		for _, part := range strings.Fields(it.Parts) {
			ps = append(ps, part)
			if rel := storage.RelOf(part); rel != "" && (rel != it.Path || it.Status != model.StatusSuccess) {
				ps = append(ps, rel)
			}
		}
		if it.Status != model.StatusSuccess && it.Path != "" {
			ps = append(ps, it.Path)
		}
		clean := map[string]any{"parts": ""}
		for _, p := range ps {
			if err := d.Delete(ctx, p); err != nil {
				s.logf(run.ID, "LEFTOVER %s could not be removed: %s", p, mask(err.Error(), d.SecretKey))
				clean = nil
			}
		}
		if clean != nil {
			if it.Status != model.StatusSuccess {
				clean["path"] = ""
			}
			s.DB.Model(&model.RunItem{}).Where("id = ?", it.ID).Updates(clean)
		}
	}
}

// ExecuteRun is the worker's task. It returns an error only when the task must be delivered again (the worker is
// stopping); every other outcome, a failed database included, is recorded on the run.
func (s *Service) ExecuteRun(ctx context.Context, runID uint) error {
	var run model.Run
	if err := s.DB.Omit("log").First(&run, runID).Error; err != nil || !oneOf(run.Status, active...) {
		return nil
	}
	if run.CancelRequested {
		s.finish(&run, model.StatusCancelled, "cancelled")
		return nil
	}
	if run.StartedAt == nil {
		now := time.Now()
		run.StartedAt, run.Stamp = &now, now.In(s.Loc).Format("20060102_1504")
	}
	run.Status = model.StatusRunning
	s.DB.Model(&run).Select("status", "started_at", "stamp").Updates(&run)

	job, err := s.job(run.JobID)
	if err != nil {
		s.finish(&run, model.StatusFailed, "the job no longer exists")
		return nil
	}
	stored, reason := s.execute(ctx, &run, job)

	s.DB.Model(&model.Run{}).Where("id = ?", run.ID).Pluck("cancel_requested", &run.CancelRequested)
	switch {
	case run.CancelRequested:
		s.finish(&run, model.StatusCancelled, "cancelled")
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		s.finish(&run, model.StatusFailed, fmt.Sprintf("timed out after %d hours", s.Settings().RunTimeoutHours))
	case ctx.Err() != nil:
		// the worker is stopping: the database in progress starts over on the next delivery
		s.DB.Model(&model.RunItem{}).Where("run_id = ? AND status = ?", run.ID, model.StatusRunning).
			Updates(map[string]any{"status": model.StatusPending, "bytes": 0})
		s.logf(run.ID, "INTERRUPTED: the worker is stopping, the run will resume")
		return ctx.Err()
	default:
		s.finish(&run, "", reason)
		s.retain(&run, job, stored)
	}
	level := map[string]string{model.StatusSuccess: "info", model.StatusCancelled: "warn", model.StatusPartial: "warn"}[run.Status]
	if level == "" {
		level = "error"
	}
	s.System(level, "run.end", run.JobName, fmt.Sprintf("run #%d %s: %d stored, %d failed, %s", run.ID, run.Status, run.OKCount, run.FailCount, human(run.Bytes)))
	failed := oneOf(run.Status, model.StatusPartial, model.StatusFailed)
	if s.Queue != nil && (job.Notify == "always" || (job.Notify == "failure" && failed)) {
		if err := s.Queue.EnqueueNotify(run.ID); err != nil {
			s.System("error", "notify.queue", run.JobName, err.Error())
		}
	}
	return nil
}

// execute backs up the unfinished databases of a run, one after the other. It returns the databases stored by
// this run and, when nothing could even start, the reason.
func (s *Service) execute(ctx context.Context, run *model.Run, job *model.Job) (stored []string, reason string) {
	srv, err := s.server(job.ServerID)
	if err != nil {
		return nil, "the server no longer exists"
	}
	st, err := s.storage(job.StorageID)
	if err != nil {
		return nil, "the destination no longer exists"
	}
	dest, err := s.dest(st)
	if err != nil {
		return nil, err.Error()
	}
	// not only in the destination's test: a remote that would spool or re-upload is refused on every run
	cctx, ccancel := context.WithTimeout(ctx, time.Minute)
	err = dest.Check(cctx)
	ccancel()
	if err != nil {
		return nil, "destination: " + mask(err.Error(), dest.SecretKey)
	}
	a, err := s.connect(ctx, srv, false)
	if err != nil {
		return nil, err.Error()
	}
	defer a.Close()

	var items []model.RunItem
	s.DB.Where("run_id = ?", run.ID).Order("id").Find(&items)
	if len(items) == 0 { // first delivery: resolve the scope against what the server has now
		s.logf(run.ID, "START job %q on %s (%s, %s) → %s", job.Name, srv.Name, srv.Engine, srv.Mode, st.Name)
		lctx, cancel := context.WithTimeout(ctx, time.Minute)
		found, err := a.eng.Databases(lctx, a.ex)
		cancel()
		if err != nil {
			return nil, "could not list the databases: " + s.toolError(lctx, err, a.secrets)
		}
		has := map[string]bool{}
		for _, d := range found {
			has[d] = true
		}
		names := job.Databases
		if job.Scope == "all" {
			skip := map[string]bool{}
			for _, d := range job.Exclude {
				skip[d] = true
			}
			names = nil
			for _, d := range found {
				if !skip[d] {
					names = append(names, d)
				}
			}
			if _, ok := a.eng.(engine.GlobalsDumper); ok {
				names = append([]string{GlobalsItem}, names...)
			}
		}
		if len(names) == 0 {
			return nil, "the server has no database to back up"
		}
		for _, d := range names {
			it := model.RunItem{RunID: run.ID, Database: d, Status: model.StatusPending}
			if d != GlobalsItem && !has[d] {
				it.Status, it.Error, it.FinishedAt = model.StatusFailed, "database not found on the server", ptr(time.Now())
				s.logf(run.ID, "FAILED %s: %s", d, it.Error)
			}
			s.DB.Create(&it)
			items = append(items, it)
		}
	}

	for i := range items {
		it := &items[i]
		if it.Status == model.StatusSuccess {
			stored = append(stored, it.Database)
		}
		if !oneOf(it.Status, model.StatusPending, model.StatusRunning) {
			continue
		}
		var cancelled bool
		s.DB.Model(&model.Run{}).Where("id = ?", run.ID).Pluck("cancel_requested", &cancelled)
		if cancelled || ctx.Err() != nil {
			break
		}
		started := time.Now()
		it.Status, it.StartedAt = model.StatusRunning, &started
		s.DB.Model(it).Select("status", "started_at").Updates(it)
		err := s.backupItem(ctx, a, dest, st, srv, job, run, it)
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			break // cancelled, timed out or stopping: the caller decides what the unfinished item becomes
		}
		if err != nil {
			msg := mask(err.Error(), append(a.secrets, dest.SecretKey)...)
			s.DB.Model(it).Updates(map[string]any{"status": model.StatusFailed, "error": msg, "bytes": 0, "finished_at": time.Now()})
			s.logf(run.ID, "FAILED %s: %s", it.Database, strings.ReplaceAll(msg, "\n", " | "))
			continue
		}
		stored = append(stored, it.Database)
		s.logf(run.ID, "STORED %s: %s (%s, %s)", it.Database, it.Path, human(it.Bytes), time.Since(started).Round(time.Second))
	}
	return stored, ""
}

// guard stops the dump as soon as the destination refuses a write: without it a remote tool would keep filling
// a channel nobody reads.
type guard struct {
	w      io.Writer
	n      atomic.Int64
	err    error
	cancel context.CancelFunc
}

func (g *guard) Write(p []byte) (int, error) {
	n, err := g.w.Write(p)
	g.n.Add(int64(n))
	if err != nil && g.err == nil {
		g.err = err
		g.cancel()
	}
	return n, err
}

// backupItem streams one database from the server to the destination: the bytes are checked, hashed and counted
// on the way, and the file gets its name only when the dump proved complete.
func (s *Service) backupItem(ctx context.Context, a *access, dest storage.Dest, st *model.Storage, srv *model.Server, job *model.Job, run *model.Run, it *model.RunItem) error {
	// a retry never reuses the name of an earlier attempt: a publish of that attempt still in flight when its
	// worker died cannot land on the file this attempt verifies and catalogues
	id := fmt.Sprint(it.ID)
	if n := len(strings.Fields(it.Parts)); n > 0 {
		id += fmt.Sprintf("-r%d", n+1)
	}
	dir, file := safe(it.Database), safe(it.Database)+"-"+run.Stamp+"-"+id+a.eng.Ext()
	dump := func(ctx context.Context, w io.Writer) error { return a.eng.Dump(ctx, a.ex, it.Database, w) }
	if it.Database == GlobalsItem {
		dir, file = "_globals", fmt.Sprintf("globals-%s-%s.sql.gz", run.Stamp, id)
		dump = func(ctx context.Context, w io.Writer) error {
			return a.eng.(engine.GlobalsDumper).DumpGlobals(ctx, a.ex, w)
		}
	}
	rel := path.Join(safe(srv.Name), dir, file)
	// where the file is going is recorded before the first byte: whatever happens next can be cleaned up
	part := storage.NewPart(rel)
	it.Path, it.Parts = rel, strings.TrimSpace(it.Parts+"\n"+part)
	if err := s.DB.Model(it).Select("path", "parts").Updates(it).Error; err != nil {
		return err
	}

	up, err := dest.Begin(ctx, rel, part)
	if err != nil {
		return fmt.Errorf("destination: %w", err)
	}
	dctx, cancel := context.WithCancel(ctx)
	defer cancel()
	hash := sha256.New()
	g := &guard{w: io.MultiWriter(up, hash), cancel: cancel}

	stop := make(chan struct{})
	go func() { // progress for whoever is watching a long dump
		t := time.NewTicker(3 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				s.DB.Model(&model.RunItem{}).Where("id = ?", it.ID).Update("bytes", g.n.Load())
			}
		}
	}()
	err = dump(dctx, g)
	close(stop)
	if err != nil {
		aerr := up.Abort()
		if g.err != nil { // the upload broke first; the dump error is only its echo
			if aerr != nil {
				return fmt.Errorf("upload failed: %w", aerr)
			}
			return fmt.Errorf("upload failed: %w", g.err)
		}
		return err
	}
	var cancelled bool
	s.DB.Model(&model.Run{}).Where("id = ?", run.ID).Pluck("cancel_requested", &cancelled)
	if cancelled { // asked to stop while the last bytes went up: do not publish
		_ = up.Abort()
		return context.Canceled
	}
	if err := up.Commit(); err != nil {
		return fmt.Errorf("upload failed: %w", err)
	}
	now := time.Now()
	it.Status, it.Bytes, it.Path, it.SHA256, it.FinishedAt, it.Error = model.StatusSuccess, g.n.Load(), rel, hex.EncodeToString(hash.Sum(nil)), &now, ""
	// the item and its catalog row appear together or not at all
	return s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(it).Error; err != nil {
			return err
		}
		tx.Where("run_id = ? AND database = ?", run.ID, it.Database).Delete(&model.Backup{}) // a redelivered item
		return tx.Create(&model.Backup{RunID: run.ID, JobID: job.ID, StorageID: st.ID, JobName: job.Name, ServerName: srv.Name,
			StorageName: st.Name, Database: it.Database, Path: rel, Bytes: it.Bytes, SHA256: it.SHA256, Class: "daily",
			Status: "stored", CreatedAt: now}).Error
	})
}

// retentionPlan decides, for the stored backups of one database, which to delete and the class of each: the
// first of its year is yearly, the first of its month monthly, the others daily. days = 0 deletes nothing.
func retentionPlan(bs []model.Backup, now time.Time, loc *time.Location, days, months, years int) (del []uint, class map[uint]string) {
	sort.Slice(bs, func(i, j int) bool { return bs[i].CreatedAt.Before(bs[j].CreatedAt) })
	class = map[uint]string{}
	seenMonth, seenYear := map[string]bool{}, map[int]bool{}
	for _, b := range bs {
		t := b.CreatedAt.In(loc)
		month := t.Format("2006-01")
		firstMonth, firstYear := !seenMonth[month], !seenYear[t.Year()]
		seenMonth[month], seenYear[t.Year()] = true, true
		keepMonth := firstMonth && months > 0 && !t.Before(now.AddDate(0, -months, 0))
		keepYear := firstYear && years > 0 && !t.Before(now.AddDate(-years, 0, 0))
		switch {
		case keepYear:
			class[b.ID] = "yearly"
		case keepMonth:
			class[b.ID] = "monthly"
		default:
			class[b.ID] = "daily"
			if days > 0 && t.Before(now.AddDate(0, 0, -days)) {
				del = append(del, b.ID)
			}
		}
	}
	return del, class
}

// retain applies the job's retention to the databases stored by this run — only those: a database that failed
// keeps every old backup it has. Nothing is deleted after a cancelled run, a run that stored nothing, or one
// where a critical database failed.
func (s *Service) retain(run *model.Run, job *model.Job, stored []string) {
	if len(stored) == 0 || !oneOf(run.Status, model.StatusSuccess, model.StatusPartial) {
		if job.RetentionDays > 0 {
			s.logf(run.ID, "CLEANUP SKIPPED: the run stored no database")
		}
		return
	}
	var failedCritical []string
	if len(job.Critical) > 0 {
		s.DB.Model(&model.RunItem{}).Where("run_id = ? AND status <> ? AND database IN ?", run.ID, model.StatusSuccess, job.Critical).Pluck("database", &failedCritical)
	}
	if len(failedCritical) > 0 {
		s.logf(run.ID, "CLEANUP SKIPPED: critical database failed: %s", strings.Join(failedCritical, ", "))
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	dests := map[uint]*storage.Dest{}
	deleted := 0
	remove := func(b model.Backup) {
		d := dests[b.StorageID]
		if d == nil {
			st, err := s.storage(b.StorageID)
			if err != nil {
				return
			}
			dd, err := s.dest(st)
			if err != nil {
				return
			}
			d = &dd
			dests[b.StorageID] = d
		}
		if err := d.Delete(ctx, b.Path); err != nil { // stays in the catalog: the next run tries again
			s.logf(run.ID, "CLEANUP FAILED %s: %s", b.Path, mask(err.Error(), d.SecretKey))
			return
		}
		s.DB.Model(&model.Backup{}).Where("id = ?", b.ID).Updates(map[string]any{"status": "deleted", "deleted_at": time.Now()})
		s.logf(run.ID, "DELETED %s (older than %d days)", b.Path, job.RetentionDays)
		s.System("info", "retention.delete", job.Name, b.Path)
		deleted++
	}
	// a job pointed at another server starts a new history: the old server's backups are never its to delete
	for _, db := range stored {
		if db == GlobalsItem {
			continue
		}
		var bs []model.Backup
		s.DB.Where("job_id = ? AND server_name = ? AND database = ? AND status = ?", job.ID, run.ServerName, db, "stored").Find(&bs)
		del, class := retentionPlan(bs, time.Now(), s.Loc, job.RetentionDays, job.RetentionMonths, job.RetentionYears)
		gone := map[uint]bool{}
		for _, id := range del {
			gone[id] = true
		}
		for _, b := range bs {
			if !gone[b.ID] {
				if b.Class != class[b.ID] {
					s.DB.Model(&model.Backup{}).Where("id = ?", b.ID).Update("class", class[b.ID])
				}
				continue
			}
			remove(b)
		}
	}
	// globals go with their databases: the globals of a run last exactly as long as a database dump of that run —
	// and none is deleted by a run whose own globals were not stored
	if job.RetentionDays > 0 && slices.Contains(stored, GlobalsItem) {
		var gl []model.Backup
		s.DB.Where("job_id = ? AND server_name = ? AND database = ? AND status = ? AND run_id <> ?", job.ID, run.ServerName, GlobalsItem, "stored", run.ID).Find(&gl)
		for _, g := range gl {
			var n int64
			s.DB.Model(&model.Backup{}).Where("run_id = ? AND database <> ? AND status = ?", g.RunID, GlobalsItem, "stored").Count(&n)
			if n == 0 {
				remove(g)
			}
		}
	}
	if deleted > 0 {
		s.logf(run.ID, "CLEANUP: %d old backups deleted", deleted)
	}
}

// RunFilter selects runs of the history.
type RunFilter struct {
	JobID         uint
	Status        string
	Limit, Offset int
}

// Runs lists the history newest first (without the logs) and the total for the filter.
func (s *Service) Runs(f RunFilter) ([]model.Run, int64) {
	q := s.DB.Model(&model.Run{})
	if f.JobID != 0 {
		q = q.Where("job_id = ?", f.JobID)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	var total int64
	q.Count(&total)
	if f.Limit <= 0 || f.Limit > 1000 {
		f.Limit = 100
	}
	var out []model.Run
	q.Omit("log").Order("id DESC").Limit(f.Limit).Offset(f.Offset).Find(&out)
	return out, total
}

// RunDetail is a run with its databases and log.
type RunDetail struct {
	model.Run
	Items []model.RunItem `json:"items"`
}

// Run returns one run in full.
func (s *Service) Run(id uint) (*RunDetail, error) {
	var d RunDetail
	if err := s.DB.First(&d.Run, id).Error; err != nil {
		return nil, NotFound("run")
	}
	s.DB.Where("run_id = ?", id).Order("id").Find(&d.Items)
	return &d, nil
}
