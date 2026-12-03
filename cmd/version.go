package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"go-webbackup/internal/server"
)

func init() {
	root.AddCommand(&cobra.Command{
		Use: "version", Short: "Print the version",
		Run: func(*cobra.Command, []string) { fmt.Println("go-webbackup", server.Version) },
	})
}
