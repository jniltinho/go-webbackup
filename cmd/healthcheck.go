package cmd

import (
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/spf13/cobra"

	"go-webbackup/internal/config"
)

func init() {
	root.AddCommand(&cobra.Command{
		Use: "healthcheck", Short: "Exit 0 when the console, the database, Redis and a worker are up",
		RunE: func(*cobra.Command, []string) error {
			path := configFile
			if path == "" {
				path = os.Getenv("GO_WEBBACKUP_CONFIG")
			}
			cfg, err := config.Load(path)
			if err != nil {
				return err
			}
			_, port, err := net.SplitHostPort(cfg.Addr)
			if err != nil {
				return err
			}
			scheme := "http"
			if cfg.TLSMode != "off" {
				scheme = "https"
			}
			// loopback only, and the console's own certificate: its name cannot be checked from here
			client := http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
			res, err := client.Get(scheme + "://127.0.0.1:" + port + "/api/health")
			if err != nil {
				return err
			}
			defer res.Body.Close()
			if res.StatusCode != http.StatusOK {
				b, _ := io.ReadAll(io.LimitReader(res.Body, 300))
				return errors.New("unhealthy: " + string(b))
			}
			return nil
		},
	})
}
