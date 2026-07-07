package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/bjarneo/cliamp/external/cider"
	"github.com/bjarneo/cliamp/player"
)

// fakeEngine is a minimal player.Engine that records whether local playback
// was invoked. Only the methods the dispatch tests touch do anything.
type fakeEngine struct {
	player.Engine
	mu         sync.Mutex
	localPlays []string
	stopped    int
	paused     int
}

func (f *fakeEngine) Play(path string, _ time.Duration) error {
	f.mu.Lock()
	f.localPlays = append(f.localPlays, path)
	f.mu.Unlock()
	return nil
}
func (f *fakeEngine) Stop()           { f.mu.Lock(); f.stopped++; f.mu.Unlock() }
func (f *fakeEngine) TogglePause()    { f.mu.Lock(); f.paused++; f.mu.Unlock() }
func (f *fakeEngine) IsPlaying() bool { return false }
func (f *fakeEngine) IsPaused() bool  { return false }

func newMockCiderServer(t *testing.T) (*cider.Controller, *[]string) {
	t.Helper()
	var paths []string
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		if r.URL.Path == "/api/v1/playback/now-playing" {
			io.WriteString(w, `{"info":{"name":"X","durationInMillis":200000,"currentPlaybackTime":10,"currentPlaybackState":2}}`)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	t.Cleanup(srv.Close)
	return cider.New(srv.URL, "t"), &paths
}

func TestDispatchRoutesCiderPathToController(t *testing.T) {
	fe := &fakeEngine{}
	ctl, paths := newMockCiderServer(t)
	d := newDispatchEngine(fe, ctl)
	defer d.Close()

	if err := d.Play(cider.TrackPath("123", "song"), time.Minute); err != nil {
		t.Fatalf("Play cider: %v", err)
	}
	if !d.isRemote() {
		t.Fatal("expected remote active after cider Play")
	}
	fe.mu.Lock()
	nLocal := len(fe.localPlays)
	fe.mu.Unlock()
	if nLocal != 0 {
		t.Errorf("local engine should not have played, got %v", fe.localPlays)
	}
	// Cider should have received a play-item POST.
	found := false
	for _, p := range *paths {
		if p == "/api/v1/playback/play-item" {
			found = true
		}
	}
	if !found {
		t.Errorf("play-item not called; paths=%v", *paths)
	}

	// Transport routes to Cider while remote.
	d.TogglePause()
	fe.mu.Lock()
	localPause := fe.paused
	fe.mu.Unlock()
	if localPause != 0 {
		t.Error("TogglePause hit local engine during remote playback")
	}
}

func TestDispatchRoutesLocalPathToEngine(t *testing.T) {
	fe := &fakeEngine{}
	ctl, _ := newMockCiderServer(t)
	d := newDispatchEngine(fe, ctl)
	defer d.Close()

	if err := d.Play("https://example.com/a.mp3", 0); err != nil {
		t.Fatalf("Play local: %v", err)
	}
	if d.isRemote() {
		t.Fatal("local path should not activate remote mode")
	}
	fe.mu.Lock()
	plays := append([]string{}, fe.localPlays...)
	fe.mu.Unlock()
	if len(plays) != 1 || plays[0] != "https://example.com/a.mp3" {
		t.Errorf("local play not routed: %v", plays)
	}
}

func TestDispatchStopLeavesRemote(t *testing.T) {
	fe := &fakeEngine{}
	ctl, _ := newMockCiderServer(t)
	d := newDispatchEngine(fe, ctl)
	defer d.Close()

	_ = d.Play(cider.TrackPath("1", "song"), time.Minute)
	d.Stop()
	if d.isRemote() {
		t.Error("Stop should clear remote mode")
	}
}

func TestDBToLinear(t *testing.T) {
	if v := dbToLinear(0); v < 0.999 || v > 1.001 {
		t.Errorf("0 dB = %v, want ~1", v)
	}
	if v := dbToLinear(-100); v != 0 {
		t.Errorf("-100 dB = %v, want 0", v)
	}
	if v := dbToLinear(-6); v <= 0 || v >= 1 {
		t.Errorf("-6 dB = %v, want between 0 and 1", v)
	}
}
