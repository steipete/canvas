//go:build unix

package cmd

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

func detachProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}

func signalDaemonGroup(proc *exec.Cmd) error {
	if proc == nil || proc.Process == nil {
		return nil
	}
	// Setpgid made this pid the process group id. A negative pid signals
	// the whole group, including a browser the daemon already started.
	err := syscall.Kill(-proc.Process.Pid, syscall.SIGKILL)
	if err == nil || errors.Is(err, syscall.ESRCH) {
		return nil
	}
	killErr := proc.Process.Kill()
	if killErr == nil || errors.Is(killErr, os.ErrProcessDone) {
		return nil
	}
	return err
}
