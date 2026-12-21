package cmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/steipete/canvas/internal/daemon"
	"github.com/steipete/canvas/internal/rpc"
	"github.com/steipete/canvas/internal/state"
)

func newServeCmd(root *rootFlags) *cobra.Command {
	var opts daemon.Config
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run canvas in the foreground",
		RunE: func(cmd *cobra.Command, args []string) error {
			stateDir, err := state.DefaultStateDir()
			if err != nil {
				return err
			}

			if sess, err := state.Load(stateDir); err == nil && sess.SocketPath != "" {
				st, statusErr := daemonStatus(rpc.NewUnixClient(sess.SocketPath, sess.Token))
				if statusErr != nil && !statusEndpointDead(statusErr) {
					return fmt.Errorf("cannot query existing daemon; retry after its current operation: %w", statusErr)
				}
				if statusErr == nil && st.Running {
					return fmt.Errorf("canvas is already running; run canvas stop before canvas serve")
				}
			} else if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}

			if err := state.Remove(stateDir); err != nil {
				return err
			}
			cfg := opts
			cfg.StateDir = stateDir
			cfg.Watch = true
			if err := prepareServeDir(&cfg); err != nil {
				return err
			}
			if cfg.TempDir {
				defer os.Remove(cfg.ServeDir)
			}
			if err := daemon.Run(cfg); err != nil && !errors.Is(err, os.ErrClosed) {
				return err
			}
			return nil
		},
	}

	bindServeFlags(cmd, &opts)
	return cmd
}
