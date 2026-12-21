//go:build integration

package browser

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"syscall"
	"testing"
	"time"
)

func TestControllerInBrowser(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<!doctype html><title>Workspace</title>
<button id="button" onclick="this.textContent='done'">click</button>
<input id="input" value="old"><textarea id="textarea">old</textarea>
<script>
window.changes = [];
document.addEventListener('change', event => changes.push(event.target.value));
</script>`))
	}))
	t.Cleanup(server.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	profile, err := os.MkdirTemp("", "canvas-test-profile-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// Chrome helpers can finish writing after the main process exits.
		deadline := time.Now().Add(5 * time.Second)
		for {
			err := os.RemoveAll(profile)
			if err == nil {
				return
			}
			if !errors.Is(err, syscall.ENOTEMPTY) || time.Now().After(deadline) {
				t.Errorf("remove browser profile: %v", err)
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	})
	controller, err := New(ctx, Options{BrowserBin: os.Getenv("CANVAS_TEST_BROWSER_BIN"), Headless: true, UserDataDir: profile, StartURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = controller.Close() })
	if location, title, err := controller.Navigate(ctx, server.URL); err != nil || location != server.URL+"/" || title != "Workspace" {
		t.Fatalf("navigate: location=%q title=%q err=%v", location, title, err)
	}
	if err := controller.Wait(ctx, "#button", "visible", 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := controller.Click(ctx, "#button"); err != nil {
		t.Fatal(err)
	}
	if text, err := controller.Text(ctx, "#button"); err != nil || text != "done" {
		t.Fatalf("button text=%q err=%v", text, err)
	}
	if values, err := controller.QueryAll(ctx, "button", "text"); err != nil || !slices.Equal(values, []string{"done"}) {
		t.Fatalf("buttons=%q err=%v", values, err)
	}
	if value, err := controller.Attr(ctx, "#button", "aria-label"); err != nil || value != nil {
		t.Fatalf("missing attribute=%v err=%v", value, err)
	}
	for _, selector := range []string{"", "#button"} {
		data, err := controller.Screenshot(ctx, selector)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := png.DecodeConfig(bytes.NewReader(data)); err != nil {
			t.Fatalf("screenshot %q: %v", selector, err)
		}
	}
	for _, selector := range []string{"#input", "#textarea"} {
		t.Run(selector, func(t *testing.T) {
			for _, step := range []struct {
				text  string
				clear bool
				want  string
			}{
				{text: "replacement", clear: true, want: "replacement"},
				{text: "+suffix", want: "replacement+suffix"},
				{clear: true, want: ""},
			} {
				if err := controller.Type(ctx, selector, step.text, step.clear); err != nil {
					t.Fatal(err)
				}
				got, err := controller.Eval(ctx, `document.querySelector('`+selector+`').value`)
				if err != nil {
					t.Fatal(err)
				}
				if got != step.want {
					t.Fatalf("value = %q, want %q", got, step.want)
				}
			}
		})
	}
	got, err := controller.Eval(ctx, `changes.filter(value => value === '').length >= 4`)
	if err != nil {
		t.Fatal(err)
	}
	if got != true {
		t.Fatal("clearing must dispatch change events with an empty value")
	}
}
