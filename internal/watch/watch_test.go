package watch

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/fsnotify/fsnotify"
)

func TestWatchDebouncesAndCancelsPendingReload(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		w := &fsnotify.Watcher{Events: make(chan fsnotify.Event)}
		var calls atomic.Int32
		go func() {
			if err := watchChanges(ctx, w, func() { calls.Add(1) }); err != nil {
				t.Error(err)
			}
		}()
		w.Events <- fsnotify.Event{Op: fsnotify.Write}
		time.Sleep(200 * time.Millisecond)
		w.Events <- fsnotify.Event{Op: fsnotify.Write}
		time.Sleep(100 * time.Millisecond)
		synctest.Wait()
		if calls.Load() != 0 {
			t.Fatal("reloaded before the write burst ended")
		}
		time.Sleep(200 * time.Millisecond)
		synctest.Wait()
		if calls.Load() != 1 {
			t.Fatalf("got %d reloads, want one", calls.Load())
		}
		w.Events <- fsnotify.Event{Op: fsnotify.Write}
		cancel()
		synctest.Wait()
		time.Sleep(time.Second)
		synctest.Wait()
		if calls.Load() != 1 {
			t.Fatal("reloaded after shutdown")
		}
	})
}
