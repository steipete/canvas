package cmd

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/steipete/canvas/internal/rpc"
	"github.com/steipete/canvas/internal/state"
)

func runCommand(t *testing.T, args ...string) string {
	t.Helper()
	cmd := newRootCmd()
	cmd.SetArgs(args)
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
		t.Fatal(err)
	}
	return buf.String()
}

func TestStatusCommand_NotRunning(t *testing.T) {
	t.Setenv("CANVAS_STATE_DIR", t.TempDir())
	if got := runCommand(t, "status"); got != "not running\n" {
		t.Fatalf("status = %q", got)
	}
}

func TestCommandsAgainstDaemon(t *testing.T) {
	for _, tc := range []struct {
		args     []string
		path     string
		response any
		want     string
	}{
		{[]string{"goto", "/yolo"}, "/goto", rpc.GotoResponse{URL: "http://127.0.0.1:1/yolo"}, "http://127.0.0.1:1/yolo\n"},
		{[]string{"eval", "1+1"}, "/eval", rpc.EvalResponse{Value: "hello"}, "hello\n"},
		{[]string{"reload"}, "/reload", rpc.ReloadResponse{OK: true}, "ok\n"},
		{[]string{"dom", "click", "#btn"}, "/dom/click", rpc.DomClickResponse{OK: true}, "ok\n"},
		{[]string{"dom", "type", "#x", "hello", "--clear"}, "/dom/type", rpc.DomTypeResponse{OK: true}, "ok\n"},
		{[]string{"dom", "wait", "#x", "--timeout", "1s"}, "/dom/wait", rpc.DomWaitResponse{OK: true, State: "visible"}, "ok\n"},
		{[]string{"dom", "#app"}, "/dom", rpc.DomResponse{Value: "<main></main>"}, "<main></main>\n"},
		{[]string{"dom", "all", "li", "--limit", "1"}, "/dom/all", rpc.DomAllResponse{Values: []string{"a", "b"}}, "a\n"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			stubResponse(t, tc.path, tc.response)
			if got := runCommand(t, tc.args...); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDomAllCommand_JSON(t *testing.T) {
	stubResponse(t, "/dom/all", rpc.DomAllResponse{Selector: "#x", Mode: "text", Values: []string{"a", "b"}})
	got := runCommand(t, "dom", "all", "#x", "--mode", "text", "--json")
	var out rpc.DomAllResponse
	if err := json.Unmarshal([]byte(got), &out); err != nil || !slices.Equal(out.Values, []string{"a", "b"}) {
		t.Fatalf("dom all = %q, err=%v", got, err)
	}
}

func TestDomAttrCommand_JSONNull(t *testing.T) {
	stubResponse(t, "/dom/attr", rpc.DomAttrResponse{Selector: "#x", Name: "data-x"})
	got := runCommand(t, "dom", "attr", "#x", "data-x", "--json")
	var out map[string]json.RawMessage
	if err := json.Unmarshal([]byte(got), &out); err != nil || string(out["value"]) != "null" {
		t.Fatalf("dom attr = %q, err=%v", got, err)
	}
}

func TestDevToolsCommand_JSON(t *testing.T) {
	const ws = "ws://127.0.0.1:5555/devtools/browser/abc"
	stubResponse(t, "/status", rpc.StatusResponse{Running: true, DevToolsPort: 5555, DevToolsWSURL: ws})
	got := runCommand(t, "devtools", "--json")
	var out rpc.StatusResponse
	if err := json.Unmarshal([]byte(got), &out); err != nil || out.DevToolsWSURL != ws || out.DevToolsPort != 5555 {
		t.Fatalf("devtools = %q, err=%v", got, err)
	}
}

func TestScreenshotCommand_WritesFile(t *testing.T) {
	want := []byte{0x89, 0x50, 0x4e, 0x47}
	stubResponse(t, "/screenshot", rpc.ScreenshotResponse{Format: "png", Base64: base64.StdEncoding.EncodeToString(want)})
	path := filepath.Join(t.TempDir(), "shot.png")
	if got := runCommand(t, "screenshot", "--out", path); got != path+"\n" {
		t.Fatalf("screenshot path = %q", got)
	}
	if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, want) {
		t.Fatalf("screenshot = %v, err=%v", data, err)
	}
}

func stubResponse(t *testing.T, path string, response any) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("CANVAS_STATE_DIR", dir)
	socket, shutdown := startUnixRPCServer(t, "synthetic", func(mux *http.ServeMux) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(response); err != nil {
				t.Error(err)
			}
		})
	})
	t.Cleanup(shutdown)
	if err := state.Save(dir, state.Session{PID: 1, SocketPath: socket, Token: "synthetic"}); err != nil {
		t.Fatal(err)
	}
}

func startUnixRPCServer(t *testing.T, token string, register func(mux *http.ServeMux)) (socketPath string, shutdown func()) {
	t.Helper()

	socketPath = shortSocketPath(t)
	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		t.Fatal(err)
	}

	h := rpc.NewHandler(token)
	register(h.Mux)

	srv := &http.Server{Handler: h}
	go func() { _ = srv.Serve(ln) }()

	return socketPath, func() {
		_ = ln.Close()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
}
