package cmd

import (
	"context"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"go-webbackup/internal/jobs"
)

func init() {
	root.AddCommand(&cobra.Command{
		Use: "worker", Short: "Run the queue worker and the scheduler",
		RunE: func(*cobra.Command, []string) error {
			s, cfg, err := open("worker")
			if err != nil {
				return err
			}
			q := jobs.NewQueue(cfg)
			defer q.Close()
			s.Queue = q
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			return jobs.RunWorker(ctx, cfg, s)
		},
	})
}
