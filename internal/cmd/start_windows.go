//go:build windows

package cmd

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"syscall"
)

func detachProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP,
		HideWindow:    true,
	}
}

func signalDaemonGroup(proc *exec.Cmd) error {
	if proc == nil || proc.Process == nil {
		return nil
	}
	// Tree kill is the Windows stand-in for signaling the Unix process
	// group that detachProcAttr creates for the daemon.
	cmd := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(proc.Process.Pid))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Run(); err == nil {
		return nil
	}
	killErr := proc.Process.Kill()
	if killErr == nil || errors.Is(killErr, os.ErrProcessDone) {
		return nil
	}
	return killErr
}
