package cider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type capturedRequest struct {
	method string
	path   string
	token  string
	body   map[string]any
}

// mockCider records the last request and serves canned responses.
func mockCider(t *testing.T, nowPlaying string) (*Controller, *capturedRequest) {
	t.Helper()
	cap := &capturedRequest{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cap.method = r.Method
		cap.path = r.URL.Path
		cap.token = r.Header.Get("apitoken")
		if b, _ := io.ReadAll(r.Body); len(b) > 0 {
			cap.body = map[string]any{}
			_ = json.Unmarshal(b, &cap.body)
		}
		if r.URL.Path == playbackBase+"/now-playing" {
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, nowPlaying)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL, "tok123"), cap
}

func TestPlayItemSendsPluralTypeAndToken(t *testing.T) {
	c, cap := mockCider(t, "")
	if err := c.PlayItem(context.Background(), PlayParams{ID: "697195462", Kind: "song"}); err != nil {
		t.Fatalf("PlayItem: %v", err)
	}
	if cap.path != playbackBase+"/play-item" {
		t.Errorf("path = %q", cap.path)
	}
	if cap.token != "tok123" {
		t.Errorf("apitoken header = %q", cap.token)
	}
	if cap.body["type"] != "songs" {
		t.Errorf("type = %v, want songs", cap.body["type"])
	}
	if cap.body["id"] != "697195462" {
		t.Errorf("id = %v", cap.body["id"])
	}
}

func TestTransportEndpoints(t *testing.T) {
	cases := []struct {
		name string
		call func(*Controller) error
		path string
	}{
		{"play", func(c *Controller) error { return c.Play(context.Background()) }, "/play"},
		{"pause", func(c *Controller) error { return c.Pause(context.Background()) }, "/pause"},
		{"playpause", func(c *Controller) error { return c.PlayPause(context.Background()) }, "/playpause"},
		{"stop", func(c *Controller) error { return c.Stop(context.Background()) }, "/stop"},
		{"next", func(c *Controller) error { return c.Next(context.Background()) }, "/next"},
		{"previous", func(c *Controller) error { return c.Previous(context.Background()) }, "/previous"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, cap := mockCider(t, "")
			if err := tc.call(c); err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			if cap.path != playbackBase+tc.path {
				t.Errorf("path = %q, want %q", cap.path, playbackBase+tc.path)
			}
			if cap.method != http.MethodPost {
				t.Errorf("method = %q", cap.method)
			}
		})
	}
}

func TestSeekAndVolumeBodies(t *testing.T) {
	c, cap := mockCider(t, "")
	if err := c.Seek(context.Background(), 90*time.Second); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	if cap.body["position"].(float64) != 90 {
		t.Errorf("seek position = %v, want 90", cap.body["position"])
	}

	if err := c.SetVolume(context.Background(), 1.7); err != nil {
		t.Fatalf("SetVolume: %v", err)
	}
	if cap.body["volume"].(float64) != 1 {
		t.Errorf("volume = %v, want clamped to 1", cap.body["volume"])
	}
}

func TestNowPlayingParsing(t *testing.T) {
	payload := `{"info":{"name":"One More Time","artistName":"Daft Punk","albumName":"Discovery","durationInMillis":320000,"currentPlaybackTime":42.5,"currentPlaybackState":2}}`
	c, _ := mockCider(t, payload)
	st, err := c.NowPlaying(context.Background())
	if err != nil {
		t.Fatalf("NowPlaying: %v", err)
	}
	if st.Title != "One More Time" || st.Artist != "Daft Punk" || st.Album != "Discovery" {
		t.Errorf("metadata = %+v", st)
	}
	if st.Position != 42500*time.Millisecond {
		t.Errorf("position = %v, want 42.5s", st.Position)
	}
	if st.Duration != 320*time.Second {
		t.Errorf("duration = %v, want 320s", st.Duration)
	}
	if !st.Playing {
		t.Error("expected Playing=true for state 2")
	}
}

func TestUnauthorized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	c := New(srv.URL, "")
	err := c.Play(context.Background())
	if err == nil {
		t.Fatal("expected error on 401")
	}
}

func TestPluralType(t *testing.T) {
	cases := map[string]string{"song": "songs", "album": "albums", "playlist": "playlists", "": "songs", "songs": "songs"}
	for in, want := range cases {
		if got := pluralType(in); got != want {
			t.Errorf("pluralType(%q) = %q, want %q", in, got, want)
		}
	}
}
