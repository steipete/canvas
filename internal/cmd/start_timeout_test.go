//go:build unix || windows

package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/steipete/canvas/internal/rpc"
	"github.com/steipete/canvas/internal/state"
)

func TestMain(m *testing.M) {
	switch os.Getenv("CANVAS_TEST_HELPER") {
	case "sleep":
		time.Sleep(45 * time.Second)
		os.Exit(0)
	case "sleep-group":
		os.Exit(runSleepGroup())
	default:
		os.Exit(m.Run())
	}
}

func runSleepGroup() int {
	child := exec.Command(os.Args[0])
	child.Env = append(withoutHelperEnv(os.Environ()), "CANVAS_TEST_HELPER=sleep")
	hideWindow(child)
	if err := child.Start(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	path := os.Getenv("CANVAS_TEST_CHILD_PID_FILE")
	if path == "" {
		fmt.Fprintln(os.Stderr, "missing child pid path")
		_ = child.Process.Kill()
		return 1
	}
	body := []byte(strconv.Itoa(child.Process.Pid))
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, body, 0o600); err != nil {
		_ = child.Process.Kill()
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = child.Process.Kill()
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	time.Sleep(45 * time.Second)
	return 0
}

func withoutHelperEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, entry := range env {
		if strings.HasPrefix(entry, "CANVAS_TEST_HELPER=") || strings.HasPrefix(entry, "CANVAS_TEST_CHILD_PID_FILE=") {
			continue
		}
		out = append(out, entry)
	}
	return out
}

func TestStartTimeoutKillsDaemonProcessGroup(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("CANVAS_STATE_DIR", stateDir)

	oldTimeout := daemonReadyTimeout
	oldSpawn := spawnDaemon
	var leader *exec.Cmd
	var childPid int
	t.Cleanup(func() {
		daemonReadyTimeout = oldTimeout
		spawnDaemon = oldSpawn
		if leader != nil {
			_ = killDaemon(leader)
		}
		killPID(childPid)
	})
	daemonReadyTimeout = 300 * time.Millisecond

	spawnDaemon = func(bin string, args []string, logFile *os.File) (*exec.Cmd, error) {
		cmd, child, err := startSleepGroup(t)
		if err != nil {
			return nil, err
		}
		leader = cmd
		childPid = child
		return cmd, nil
	}

	cmd := newStartCmd(&rootFlags{})
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	cmd.SetArgs([]string{"--dir", t.TempDir()})
	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "timed out waiting for daemon") {
		t.Fatalf("error = %v", err)
	}
	if leader == nil || leader.Process == nil || childPid == 0 {
		t.Fatal("daemon process group was not started")
	}
	waitUntil(t, leader.Process.Pid, false)
	waitUntil(t, childPid, false)
}

func TestStartSuccessLeavesSpawnedDaemonRunning(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("CANVAS_STATE_DIR", stateDir)

	socketPath, shutdown := startStatusServer(t)
	t.Cleanup(shutdown)

	oldSpawn := spawnDaemon
	var leader *exec.Cmd
	var childPid int
	t.Cleanup(func() {
		spawnDaemon = oldSpawn
		if leader != nil {
			_ = killDaemon(leader)
		}
		killPID(childPid)
	})

	spawnDaemon = func(bin string, args []string, logFile *os.File) (*exec.Cmd, error) {
		cmd, child, err := startSleepGroup(t)
		if err != nil {
			return nil, err
		}
		leader = cmd
		childPid = child
		if err := state.Save(stateDir, state.Session{
			PID:        cmd.Process.Pid,
			SocketPath: socketPath,
			Token:      "token456",
		}); err != nil {
			return nil, err
		}
		return cmd, nil
	}

	cmd := newStartCmd(&rootFlags{})
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	cmd.SetArgs([]string{"--dir", t.TempDir()})
	var buf bytes.Buffer
	restore, err := captureStdout(&buf)
	if err != nil {
		t.Fatal(err)
	}
	err = cmd.Execute()
	if restoreErr := restore(); restoreErr != nil {
		t.Fatal(restoreErr)
	}
	if err != nil {
		t.Fatalf("start: %v; output %q", err, buf.String())
	}
	if leader == nil || leader.Process == nil || childPid == 0 {
		t.Fatal("daemon process group was not started")
	}
	waitUntil(t, leader.Process.Pid, true)
	waitUntil(t, childPid, true)
	if !strings.Contains(buf.String(), "running:") {
		t.Fatalf("output = %q", buf.String())
	}
}

func startSleepGroup(t *testing.T) (*exec.Cmd, int, error) {
	t.Helper()
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(withoutHelperEnv(os.Environ()),
		"CANVAS_TEST_HELPER=sleep-group",
		"CANVAS_TEST_CHILD_PID_FILE="+pidFile,
	)
	cmd.SysProcAttr = detachProcAttr()
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		return nil, 0, err
	}
	child, err := readChildPID(cmd, pidFile, 5*time.Second)
	if err != nil {
		_ = killDaemon(cmd)
		return nil, 0, err
	}
	return cmd, child, nil
}

func readChildPID(leader *exec.Cmd, path string, timeout time.Duration) (int, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if leader.Process == nil || !pidAlive(leader.Process.Pid) {
			return 0, errors.New("sleeper exited before reporting its child")
		}
		body, err := os.ReadFile(path)
		if err == nil {
			pid, convErr := strconv.Atoi(strings.TrimSpace(string(body)))
			if convErr == nil && pid > 0 {
				return pid, nil
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	return 0, errors.New("timed out waiting for sleeper child pid")
}

func waitUntil(t *testing.T, pid int, wantAlive bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if pidAlive(pid) == wantAlive {
			return
		}
		if time.Now().After(deadline) {
			if wantAlive {
				t.Fatalf("pid %d is not running", pid)
			}
			t.Fatalf("pid %d is still running", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func startStatusServer(t *testing.T) (string, func()) {
	t.Helper()
	socketPath := filepath.Join(os.TempDir(), fmt.Sprintf("cv-%d-%d.sock", os.Getpid(), time.Now().UnixNano()))
	if len(socketPath) > 100 {
		t.Fatalf("socket path too long for this platform: %s", socketPath)
	}
	_ = os.Remove(socketPath)
	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		t.Fatal(err)
	}
	handler := rpc.NewHandler("token456")
	handler.Mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(rpc.StatusResponse{
			Running:  true,
			HTTPAddr: "127.0.0.1",
			HTTPPort: 2222,
			Dir:      "/tmp/new",
		})
	})
	srv := &http.Server{Handler: handler}
	go func() { _ = srv.Serve(ln) }()
	return socketPath, func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		_ = ln.Close()
		_ = os.Remove(socketPath)
	}
}
