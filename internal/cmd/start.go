package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/steipete/canvas/internal/daemon"
	"github.com/steipete/canvas/internal/rpc"
	"github.com/steipete/canvas/internal/state"
)

func newStartCmd(root *rootFlags) *cobra.Command {
	var opts daemon.Config
	var restart bool

	cmd := &cobra.Command{
		Use:   "start",
		Short: "Start canvas in the background (daemon)",
		RunE: func(cmd *cobra.Command, args []string) error {
			stateDir, err := state.DefaultStateDir()
			if err != nil {
				return err
			}

			if s, err := state.Load(stateDir); err == nil && s.SocketPath != "" {
				c := rpc.NewUnixClient(s.SocketPath, s.Token)
				st, err := daemonStatus(c)
				switch {
				case err != nil && !statusEndpointDead(err):
					return fmt.Errorf("cannot query the existing daemon; let its current operation finish and retry canvas start: %w", err)
				case st.Running && err == nil:
					if !restart {
						return printRunning(root, st, false)
					}
					if err := stopSession(c, s, stateDir); err != nil {
						return err
					}
				default:
					if err := state.Remove(stateDir); err != nil {
						return err
					}
				}
			} else if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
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

			cfg := opts
			if err := prepareServeDir(&cfg); err != nil {
				return err
			}
			ready := false
			if cfg.TempDir {
				defer func() {
					if !ready {
						_ = os.Remove(cfg.ServeDir)
					}
				}()
			}
			daemonArgs := []string{
				"daemon",
				"--state-dir=" + stateDir,
				"--dir=" + cfg.ServeDir,
				"--port", fmt.Sprint(cfg.HTTPPort),
				"--devtools-port", fmt.Sprint(cfg.DevToolsPort),
				fmt.Sprintf("--app=%t", cfg.App),
				fmt.Sprintf("--stealth=%t", cfg.Stealth),
				"--window-size=" + cfg.WindowSize,
			}
			if cfg.Headless {
				daemonArgs = append(daemonArgs, "--headless")
			}
			if cfg.BrowserBin != "" {
				daemonArgs = append(daemonArgs, "--browser-bin="+cfg.BrowserBin)
			}
			if cfg.TempDir {
				daemonArgs = append(daemonArgs, "--temp-dir")
			}

			proc, err := spawnDaemon(os.Args[0], daemonArgs, logFile)
			if err != nil {
				return err
			}

			st, err := awaitDaemonReady(stateDir, daemonReadyTimeout)
			if err != nil {
				// The daemon was detached into its own process group. Stop that
				// group before returning, or it keeps running where canvas stop
				// cannot see it and a later start launches another one.
				if killErr := killDaemon(proc); killErr != nil {
					err = fmt.Errorf("%w (failed to stop the new daemon: %v)", err, killErr)
				}
				return fmt.Errorf("%w (see %s)", err, logPath)
			}

			ready = true
			return printRunning(root, st, false)
		},
	}

	bindServeFlags(cmd, &opts)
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
