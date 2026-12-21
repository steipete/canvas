package cmd

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/steipete/canvas/internal/daemon"
)

func newDaemonCmd() *cobra.Command {
	var cfg daemon.Config

	cmd := &cobra.Command{
		Use:    "daemon",
		Hidden: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg.Watch = true
			return daemon.Run(cfg)
		},
	}

	cmd.Flags().StringVar(&cfg.StateDir, "state-dir", "", "State directory")
	cmd.Flags().StringVar(&cfg.ServeDir, "dir", "", "Directory to serve")
	cmd.Flags().IntVar(&cfg.HTTPPort, "port", 0, "HTTP port")
	bindBrowserFlags(cmd, &cfg)
	cmd.Flags().BoolVar(&cfg.TempDir, "temp-dir", false, "Remove served directory on shutdown")

	_ = cmd.MarkFlagRequired("state-dir")
	_ = cmd.MarkFlagRequired("dir")
	return cmd
}

func bindServeFlags(cmd *cobra.Command, cfg *daemon.Config) {
	cmd.Flags().StringVar(&cfg.ServeDir, "dir", "", "Directory to serve (defaults to a temporary directory)")
	cmd.Flags().IntVar(&cfg.HTTPPort, "port", 0, "HTTP port (0 picks a random free port)")
	bindBrowserFlags(cmd, cfg)
}

func bindBrowserFlags(cmd *cobra.Command, cfg *daemon.Config) {
	cmd.Flags().IntVar(&cfg.DevToolsPort, "devtools-port", 0, "DevTools remote debugging port (0 picks a random free port)")
	cmd.Flags().BoolVar(&cfg.Headless, "headless", false, "Run browser headless")
	cmd.Flags().BoolVar(&cfg.App, "app", true, "Launch browser in app mode (chromeless window)")
	cmd.Flags().BoolVar(&cfg.Stealth, "stealth", true, "Best-effort automation detection reduction")
	cmd.Flags().StringVar(&cfg.WindowSize, "window-size", "1280,720", "Browser window size, e.g. 1280,720")
	cmd.Flags().StringVar(&cfg.BrowserBin, "browser-bin", "", "Chromium/Chrome binary path (optional)")
}

func prepareServeDir(cfg *daemon.Config) error {
	if cfg.ServeDir != "" {
		return os.MkdirAll(cfg.ServeDir, 0o755)
	}
	dir, err := os.MkdirTemp("", "canvas-*")
	if err != nil {
		return err
	}
	cfg.ServeDir = dir
	cfg.TempDir = true
	return nil
}
