package cmd

import (
	"context"
	"log/slog"
	"os/signal"
	"syscall"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/spf13/cobra"

	"go-webbackup/internal/jobs"
	"go-webbackup/internal/server"
)

func init() {
	root.AddCommand(&cobra.Command{
		Use: "serve", Short: "Serve the web console and the API",
		RunE: func(*cobra.Command, []string) error {
			s, cfg, err := open("web")
			if err != nil {
				return err
			}
			q := jobs.NewQueue(cfg)
			defer q.Close()
			s.Queue = q
			file, err := s.EnsureAdmin()
			if err != nil {
				return err
			}
			if file != "" {
				slog.Info("first start: user admin created, its generated password is in a file readable by this account only", "file", file)
			}
			tlsConf, err := server.TLSConfig(cfg)
			if err != nil {
				return err
			}
			srv := server.New(s, cfg)
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			s.System("info", "web.start", "", "listening on "+cfg.Addr+", TLS "+cfg.TLSMode+", version "+server.Version)
			slog.Info("console started", "addr", cfg.Addr, "tls", cfg.TLSMode, "version", server.Version)
			return echo.StartConfig{Address: cfg.Addr, HideBanner: true, HidePort: true, TLSConfig: tlsConf,
				GracefulTimeout: 15 * time.Second}.Start(ctx, srv.E)
		},
	})
}
