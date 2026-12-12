package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/steipete/canvas/internal/rpc"
	"github.com/steipete/canvas/internal/state"
)

func newStartCmd(root *rootFlags) *cobra.Command {
	var (
		dir          string
		port         int
		devToolsPort int
		headless     bool
		app          bool
		windowSize   string
		browserBin   string
		stealth      bool
		restart      bool
	)

	cmd := &cobra.Command{
		Use:   "start",
		Short: "Start canvas in the background (daemon)",
		RunE: func(cmd *cobra.Command, args []string) error {
			stateDir, err := state.DefaultStateDir()
			if err != nil {
				return err
			}

			// If already running, just report status (unless restarting).
			if s, err := state.Load(stateDir); err == nil && s.SocketPath != "" {
				c := rpc.NewUnixClient(s.SocketPath, s.Token)
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				st, stErr := c.Status(ctx)
				cancel()
				if stErr == nil && st.Running {
					if restart {
						ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
						_, _ = c.Stop(ctx)
						cancel()
						_ = state.Remove(stateDir)
					} else {
						if root.jsonOutput {
							return printJSON(st)
						}
						fmt.Fprintf(os.Stdout, "running: http://%s:%d/\n", st.HTTPAddr, st.HTTPPort)
						fmt.Fprintf(os.Stdout, "dir: %s\n", st.Dir)
						if st.DevToolsWSURL != "" {
							fmt.Fprintf(os.Stdout, "devtools: %s\n", st.DevToolsWSURL)
						} else if st.DevToolsPort != 0 {
							fmt.Fprintf(os.Stdout, "devtools-port: %d\n", st.DevToolsPort)
						}
						return nil
					}
				} else if stErr == nil || statusEndpointDead(stErr) {
					// Stale session; remove and proceed.
					_ = state.Remove(stateDir)
				} else {
					// Not a dead socket. Leave the running daemon in place.
					return fmt.Errorf("cannot query the existing daemon; let its current operation finish and retry canvas start: %w", stErr)
				}
			}

			tempDir := false
			if dir == "" {
				d, err := os.MkdirTemp("", "canvas-*")
				if err != nil {
					return err
				}
				dir = d
				tempDir = true
			} else {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return err
				}
			}

			if err := os.MkdirAll(stateDir, 0o700); err != nil {
				return err
			}

			logPath := filepath.Join(stateDir, "daemon.log")
			logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
			if err != nil {
				return err
			}
			defer logFile.Close()

			args2 := []string{
				"daemon",
				"--state-dir", stateDir,
				"--dir", dir,
				"--port", fmt.Sprintf("%d", port),
				"--devtools-port", fmt.Sprintf("%d", devToolsPort),
				"--app", fmt.Sprintf("%t", app),
				"--stealth", fmt.Sprintf("%t", stealth),
				"--window-size", windowSize,
			}
			if headless {
				args2 = append(args2, "--headless")
			}
			if browserBin != "" {
				args2 = append(args2, "--browser-bin", browserBin)
			}
			if tempDir {
				args2 = append(args2, "--temp-dir")
			}

			proc, err := spawnDaemon(os.Args[0], args2, logFile)
			if err != nil {
				return err
			}

			sess, err := awaitDaemonReady(stateDir, daemonReadyTimeout)
			if err != nil {
				// The daemon was detached into its own process group. Stop that
				// group before returning, or it keeps running where canvas stop
				// cannot see it and a later start launches another one.
				if killErr := killDaemon(proc); killErr != nil {
					err = fmt.Errorf("%w (failed to stop the new daemon: %v)", err, killErr)
				}
				return fmt.Errorf("%w (see %s)", err, logPath)
			}

			c := rpc.NewUnixClient(sess.SocketPath, sess.Token)
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			st, _ := c.Status(ctx)
			cancel()

			if root.jsonOutput {
				return printJSON(st)
			}
			fmt.Fprintf(os.Stdout, "running: http://%s:%d/\n", st.HTTPAddr, st.HTTPPort)
			fmt.Fprintf(os.Stdout, "dir: %s\n", st.Dir)
			if st.DevToolsWSURL != "" {
				fmt.Fprintf(os.Stdout, "devtools: %s\n", st.DevToolsWSURL)
			} else if st.DevToolsPort != 0 {
				fmt.Fprintf(os.Stdout, "devtools-port: %d\n", st.DevToolsPort)
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&dir, "dir", "", "Directory to serve (defaults to a temporary directory)")
	cmd.Flags().IntVar(&port, "port", 0, "HTTP port (0 picks a random free port)")
	cmd.Flags().IntVar(&devToolsPort, "devtools-port", 0, "DevTools remote debugging port (0 picks a random free port)")
	cmd.Flags().BoolVar(&headless, "headless", false, "Run browser headless")
	cmd.Flags().BoolVar(&app, "app", true, "Launch browser in app mode (chromeless window)")
	cmd.Flags().BoolVar(&stealth, "stealth", true, "Best-effort automation detection reduction")
	cmd.Flags().StringVar(&windowSize, "window-size", "1280,720", "Browser window size, e.g. 1280,720")
	cmd.Flags().StringVar(&browserBin, "browser-bin", "", "Chromium/Chrome binary path (optional)")
	cmd.Flags().BoolVar(&restart, "restart", false, "Restart if already running")

	return cmd
}

// Only a missing socket or refused connection establishes endpoint death.
func statusEndpointDead(err error) bool {
	return errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ECONNREFUSED)
}

// daemonReadyTimeout is how long start waits for the detached daemon.
// Tests shorten it. Production stays at 15 seconds.
var daemonReadyTimeout = 15 * time.Second

var spawnDaemon = func(bin string, args []string, logFile *os.File) (*exec.Cmd, error) {
	proc := exec.Command(bin, args...)
	proc.Stdout = logFile
	proc.Stderr = logFile
	proc.Stdin = nil
	proc.SysProcAttr = detachProcAttr()
	if err := proc.Start(); err != nil {
		return nil, err
	}
	return proc, nil
}

func killDaemon(proc *exec.Cmd) error {
	if proc == nil || proc.Process == nil || proc.ProcessState != nil {
		return nil
	}
	signalErr := signalDaemonGroup(proc)
	waitErr := proc.Wait()
	if signalErr != nil {
		return signalErr
	}
	if waitErr == nil {
		return nil
	}
	var exitErr *exec.ExitError
	if errors.As(waitErr, &exitErr) || errors.Is(waitErr, os.ErrProcessDone) || errors.Is(waitErr, syscall.ECHILD) {
		return nil
	}
	return waitErr
}
