package cmd

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/steipete/canvas/internal/rpc"
)

func TestInvalidScopeBeforeSessionAccess(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	stateDir := t.TempDir()
	t.Setenv("CANVAS_STATE_DIR", stateDir)
	if err := os.WriteFile(filepath.Join(stateDir, "session.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, prefix := range []string{
		"start --dir", "start --restart --browser-bin", "serve --dir", "serve --browser-bin", "serve --window-size",
		"daemon --state-dir", "screenshot --selector", "screenshot --out", "dom query p --mode", "dom all li --mode", "dom wait p --state",
	} {
		for _, value := range [][]string{{""}, {"  "}, nil, {"--json"}, {"-h"}, {"--typo"}} {
			args := strings.Fields(prefix)
			assertScopeError(t, args[len(args)-1], append(args, value...)...)
		}
	}
	assertScopeError(t, "--limit", "dom", "all", "li", "--limit=-1")
	for _, v := range []string{"", " \t "} {
		for _, prefix := range []string{"dom", "dom query", "dom all", "dom click", "dom wait"} {
			assertScopeError(t, "selector", append(strings.Fields(prefix), v)...)
		}
		assertScopeError(t, "path", "goto", v)
		assertScopeError(t, "selector", "dom", "type", v, "data")
		assertScopeError(t, "selector", "dom", "attr", v, "id")
		assertScopeError(t, "attribute", "dom", "attr", "p", v)
		t.Setenv("CANVAS_STATE_DIR", v)
		assertScopeError(t, "CANVAS_STATE_DIR", "status")
		assertScopeError(t, "CANVAS_STATE_DIR", "stop")
		t.Setenv("CANVAS_STATE_DIR", stateDir)
	}
}

func assertScopeError(t *testing.T, target string, args ...string) {
	t.Helper()
	c := newRootCmd(args)
	c.SetOut(io.Discard)
	c.SetErr(io.Discard)
	if err := c.Execute(); err == nil || !strings.Contains(err.Error(), target) {
		t.Errorf("%q: want error naming %s, got %v", args, target, err)
	}
}

func TestExplicitDashPath(t *testing.T) {
	t.Chdir(t.TempDir())
	stubResponse(t, "/screenshot", rpc.ScreenshotResponse{Format: "png", Base64: "cG5n"})
	if got := runCommand(t, "screenshot", "--out=-capture.png"); got != "-capture.png\n" {
		t.Fatalf("path = %q", got)
	}
}
