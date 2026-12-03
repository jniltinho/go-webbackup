// Package jobs is the background queue: Asynq on Redis. The web process enqueues and inspects; the worker
// executes, schedules and reconciles.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/hibiken/asynq"

	"go-webbackup/internal/config"
	"go-webbackup/internal/service"
)

const (
	typeRun     = "backup:run"
	typeTrigger = "job:trigger"
	typeNotify  = "notify:run"
	queueRuns   = "default"
	queueLow    = "low"
)

type payload struct {
	RunID uint   `json:"run_id,omitempty"`
	JobID uint   `json:"job_id,omitempty"`
	Cron  string `json:"cron,omitempty"`
}

func task(kind string, p payload) *asynq.Task {
	b, _ := json.Marshal(p)
	return asynq.NewTask(kind, b)
}

func runTaskID(id uint) string { return fmt.Sprintf("run:%d", id) }

// Queue implements service.Queue.
type Queue struct {
	client *asynq.Client
	insp   *asynq.Inspector
}

func redisOpt(cfg config.Config) asynq.RedisClientOpt {
	return asynq.RedisClientOpt{Addr: cfg.RedisAddr, Password: cfg.RedisPassword, DialTimeout: 5 * time.Second}
}

// NewQueue connects the client side.
func NewQueue(cfg config.Config) *Queue {
	return &Queue{client: asynq.NewClient(redisOpt(cfg)), insp: asynq.NewInspector(redisOpt(cfg))}
}

// Close releases the connections.
func (q *Queue) Close() {
	q.client.Close()
	q.insp.Close()
}

// EnqueueRun implements service.Queue. A task-id conflict means an earlier attempt already got through.
func (q *Queue) EnqueueRun(runID uint, timeout time.Duration) error {
	_, err := q.client.Enqueue(task(typeRun, payload{RunID: runID}), asynq.Queue(queueRuns), asynq.TaskID(runTaskID(runID)),
		asynq.MaxRetry(3), asynq.Timeout(timeout))
	if errors.Is(err, asynq.ErrTaskIDConflict) {
		return nil
	}
	return err
}

// EnqueueNotify implements service.Queue.
func (q *Queue) EnqueueNotify(runID uint) error {
	_, err := q.client.Enqueue(task(typeNotify, payload{RunID: runID}), asynq.Queue(queueLow), asynq.TaskID(fmt.Sprintf("notify:%d", runID)),
		asynq.MaxRetry(5), asynq.Timeout(2*time.Minute))
	if errors.Is(err, asynq.ErrTaskIDConflict) {
		return nil
	}
	return err
}

// CancelRun implements service.Queue: a task not yet taken is deleted, a task being processed is signalled.
func (q *Queue) CancelRun(runID uint) error {
	if err := q.insp.DeleteTask(queueRuns, runTaskID(runID)); err == nil {
		return nil
	}
	return q.insp.CancelProcessing(runTaskID(runID))
}

// RunTaskAlive implements service.Queue.
func (q *Queue) RunTaskAlive(runID uint) (bool, error) {
	info, err := q.insp.GetTaskInfo(queueRuns, runTaskID(runID))
	if errors.Is(err, asynq.ErrTaskNotFound) || errors.Is(err, asynq.ErrQueueNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	switch info.State {
	case asynq.TaskStatePending, asynq.TaskStateActive, asynq.TaskStateScheduled, asynq.TaskStateRetry:
		return true, nil
	}
	return false, nil
}

// WorkerAlive implements service.Queue.
func (q *Queue) WorkerAlive() (bool, error) {
	servers, err := q.insp.Servers()
	return len(servers) > 0, err
}

// schedules feeds the periodic task manager from the jobs table.
type schedules struct{ s *service.Service }

func (p schedules) GetConfigs() ([]*asynq.PeriodicTaskConfig, error) {
	var out []*asynq.PeriodicTaskConfig
	for _, sc := range p.s.Schedules() {
		out = append(out, &asynq.PeriodicTaskConfig{Cronspec: sc.Cron, Task: task(typeTrigger, payload{JobID: sc.JobID, Cron: sc.Cron}),
			// a trigger that cannot be served within the minute is stale: never retried, never run later
			Opts: []asynq.Option{asynq.Queue(queueRuns), asynq.MaxRetry(0), asynq.Timeout(time.Minute)}})
	}
	return out, nil
}

// RunWorker serves the queues, the schedule and the reconciliation until ctx ends.
func RunWorker(ctx context.Context, cfg config.Config, s *service.Service) error {
	loc, _ := cfg.Location()
	srv := asynq.NewServer(redisOpt(cfg), asynq.Config{
		Concurrency: cfg.WorkerConcurrency + 1, // runs, plus room for triggers and notifications
		Queues:      map[string]int{queueRuns: 5, queueLow: 1},
		// a run handed back by a stopping worker should resume soon, not after an exponential back-off
		RetryDelayFunc:  func(int, error, *asynq.Task) time.Duration { return 15 * time.Second },
		ShutdownTimeout: 20 * time.Second,
		LogLevel:        asynq.WarnLevel,
	})
	mux := asynq.NewServeMux()
	sem := make(chan struct{}, cfg.WorkerConcurrency) // at most this many runs dump at once
	mux.HandleFunc(typeRun, func(ctx context.Context, t *asynq.Task) error {
		var p payload
		if json.Unmarshal(t.Payload(), &p) != nil {
			return nil
		}
		select {
		case sem <- struct{}{}:
			defer func() { <-sem }()
		case <-ctx.Done():
			return ctx.Err()
		}
		return s.ExecuteRun(ctx, p.RunID)
	})
	mux.HandleFunc(typeTrigger, func(_ context.Context, t *asynq.Task) error {
		var p payload
		if json.Unmarshal(t.Payload(), &p) == nil {
			s.TriggerScheduled(p.JobID, p.Cron)
		}
		return nil
	})
	mux.HandleFunc(typeNotify, func(_ context.Context, t *asynq.Task) error {
		var p payload
		if json.Unmarshal(t.Payload(), &p) != nil {
			return nil
		}
		return s.NotifyRun(p.RunID)
	})
	mgr, err := asynq.NewPeriodicTaskManager(asynq.PeriodicTaskManagerOpts{
		RedisConnOpt: redisOpt(cfg), PeriodicTaskConfigProvider: schedules{s}, SyncInterval: 30 * time.Second,
		SchedulerOpts: &asynq.SchedulerOpts{Location: loc, LogLevel: asynq.WarnLevel},
	})
	if err != nil {
		return err
	}
	if err := srv.Start(mux); err != nil {
		return err
	}
	if err := mgr.Start(); err != nil {
		srv.Shutdown()
		return err
	}
	s.System("info", "worker.start", "", fmt.Sprintf("concurrency %d, time zone %s", cfg.WorkerConcurrency, loc))
	slog.Info("worker started", "concurrency", cfg.WorkerConcurrency, "redis", cfg.RedisAddr)
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	prune := 0
	for {
		s.Reconcile()
		if prune%1440 == 0 {
			s.PruneEvents()
		}
		prune++
		select {
		case <-ctx.Done():
			mgr.Shutdown()
			srv.Shutdown()
			return nil
		case <-tick.C:
		}
	}
}
