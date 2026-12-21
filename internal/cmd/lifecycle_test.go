package cmd

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"testing"

	"github.com/steipete/canvas/internal/rpc"
	"github.com/steipete/canvas/internal/state"
)

func TestStartPassesExplicitBooleanFlags(t *testing.T) {
	t.Setenv("CANVAS_STATE_DIR", t.TempDir())
	old := spawnDaemon
	t.Cleanup(func() { spawnDaemon = old })
	intercepted := errors.New("intercept daemon")
	spawnDaemon = func(_ string, args []string, _ *os.File) (*exec.Cmd, error) {
		daemon := newDaemonCmd()
		if err := daemon.ParseFlags(args[1:]); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"app", "stealth"} {
			if got, err := daemon.Flags().GetBool(name); err != nil || got {
				t.Errorf("--%s=false became %t (err %v)", name, got, err)
			}
		}
		if args := daemon.Flags().Args(); len(args) != 0 {
			t.Errorf("unexpected positional args: %v", args)
		}
		return nil, intercepted
	}
	cmd := newRootCmd()
	cmd.SetArgs([]string{"start", "--dir", t.TempDir(), "--app=false", "--stealth=false"})
	if err := cmd.Execute(); !errors.Is(err, intercepted) {
		t.Fatal(err)
	}
}

func TestFailedStopPreservesSession(t *testing.T) {
	for _, args := range [][]string{{"stop"}, {"start", "--restart"}} {
		t.Run(args[0], func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("CANVAS_STATE_DIR", dir)
			socket, closeServer := startUnixRPCServer(t, "synthetic", func(mux *http.ServeMux) {
				mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
					_ = json.NewEncoder(w).Encode(rpc.StatusResponse{Running: true})
				})
				mux.HandleFunc("/stop", func(w http.ResponseWriter, r *http.Request) {
					http.Error(w, "busy", http.StatusServiceUnavailable)
				})
			})
			defer closeServer()
			if err := state.Save(dir, state.Session{SocketPath: socket, Token: "synthetic"}); err != nil {
				t.Fatal(err)
			}
			old := spawnDaemon
			t.Cleanup(func() { spawnDaemon = old })
			spawnDaemon = func(_ string, _ []string, _ *os.File) (*exec.Cmd, error) {
				t.Error("attempted to replace a running daemon")
				return nil, errors.New("unexpected launch")
			}
			cmd := newRootCmd()
			cmd.SetArgs(args)
			if err := cmd.Execute(); err == nil {
				t.Error("expected stop failure")
			}
			if session, err := state.Load(dir); err != nil || session.SocketPath != socket {
				t.Errorf("lost session: %v", err)
			}
		})
	}
}

func TestStopPreservesReplacement(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CANVAS_STATE_DIR", dir)
	replacement := state.Session{PID: 2, SocketPath: shortSocketPath(t), Token: "new"}
	socket, shutdown := startUnixRPCServer(t, "old", func(mux *http.ServeMux) {
		mux.HandleFunc("/stop", func(w http.ResponseWriter, r *http.Request) {
			if err := state.Save(dir, replacement); err != nil {
				t.Error(err)
			}
			_ = json.NewEncoder(w).Encode(rpc.StopResponse{OK: true})
		})
	})
	defer shutdown()
	if err := state.Save(dir, state.Session{PID: 1, SocketPath: socket, Token: "old"}); err != nil {
		t.Fatal(err)
	}
	cmd := newRootCmd()
	cmd.SetArgs([]string{"stop"})
	if err := cmd.Execute(); err == nil {
		t.Error("expected session change error")
	}
	if current, err := state.Load(dir); err != nil || current.PID != replacement.PID {
		t.Fatalf("lost replacement session: %v", err)
	}
}
