package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/steipete/canvas/internal/rpc"
	"github.com/steipete/canvas/internal/state"
)

func newStopCmd(root *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "stop",
		Aliases: []string{"close"},
		Short:   "Stop canvas (server + controlled browser)",
		RunE: func(cmd *cobra.Command, args []string) error {
			c, sess, stateDir, err := mustClient()
			if errors.Is(err, os.ErrNotExist) {
				if root.jsonOutput {
					return printJSON(map[string]any{"running": false})
				}
				fmt.Fprintln(os.Stdout, "not running")
				return nil
			}

			if err != nil {
				return err
			}
			if err := stopSession(c, sess, stateDir); err != nil {
				return err
			}

			if root.jsonOutput {
				return printJSON(map[string]any{"ok": true})
			}
			fmt.Fprintln(os.Stdout, "stopped")
			return nil
		},
	}
	return cmd
}

func stopSession(c *rpc.Client, sess state.Session, stateDir string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	reply, err := c.Stop(ctx)
	if err != nil && !statusEndpointDead(err) {
		return fmt.Errorf("cannot stop the existing daemon: %w", err)
	}
	if err == nil && !reply.OK {
		return errors.New("daemon did not confirm shutdown")
	}

	current, err := state.Load(stateDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if current.PID != sess.PID || current.SocketPath != sess.SocketPath || current.Token != sess.Token {
		return errors.New("canvas session changed during shutdown")
	}
	return state.Remove(stateDir)
}
