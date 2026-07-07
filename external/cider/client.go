// Package cider is a client for the Cider Apple Music player's local control
// API (https://cider.sh). It lets cliamp drive a running Cider instance —
// which performs licensed FairPlay playback — instead of decoding audio
// itself. cliamp becomes a remote/now-playing UI; Cider produces the sound.
//
// The API listens on http://localhost:10767 by default. Requests authenticate
// with an `apitoken` header (generated in Cider under Settings → Connectivity →
// Manage External Application Access). Playback endpoints are nested under
// /api/v1/playback.
package cider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	// DefaultBaseURL is Cider's local RPC server address.
	DefaultBaseURL = "http://localhost:10767"

	playbackBase = "/api/v1/playback"
)

// Controller talks to a running Cider instance.
type Controller struct {
	base  string
	token string
	http  *http.Client
}

// New returns a Controller for the given base URL (empty = DefaultBaseURL) and
// API token. The token may be empty if the user disabled auth in Cider.
func New(baseURL, token string) *Controller {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Controller{
		base:  baseURL,
		token: token,
		http:  &http.Client{Timeout: 10 * time.Second},
	}
}

// PlayParams identifies an Apple Music item to play, mirroring the
// attributes.playParams object from the Apple Music API.
type PlayParams struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
}

// PlayItem tells Cider to load and play the given Apple Music item.
func (c *Controller) PlayItem(ctx context.Context, p PlayParams) error {
	kind := p.Kind
	if kind == "" {
		kind = "song"
	}
	// Cider accepts {type, id}; type is the pluralized Apple Music resource
	// type (songs, albums, playlists). playParams.kind is singular, so map it.
	body := map[string]any{"type": pluralType(kind), "id": p.ID}
	return c.post(ctx, "/play-item", body, nil)
}

// Play resumes playback of the current item.
func (c *Controller) Play(ctx context.Context) error { return c.post(ctx, "/play", nil, nil) }

// Pause pauses the current item.
func (c *Controller) Pause(ctx context.Context) error { return c.post(ctx, "/pause", nil, nil) }

// PlayPause toggles the play/pause state.
func (c *Controller) PlayPause(ctx context.Context) error {
	return c.post(ctx, "/playpause", nil, nil)
}

// Stop stops playback.
func (c *Controller) Stop(ctx context.Context) error { return c.post(ctx, "/stop", nil, nil) }

// Next advances to the next item in Cider's queue.
func (c *Controller) Next(ctx context.Context) error { return c.post(ctx, "/next", nil, nil) }

// Previous returns to the previous item in Cider's queue.
func (c *Controller) Previous(ctx context.Context) error {
	return c.post(ctx, "/previous", nil, nil)
}

// Seek moves playback to the given absolute position.
func (c *Controller) Seek(ctx context.Context, pos time.Duration) error {
	// Cider's seek endpoint takes seconds (fractional allowed).
	body := map[string]any{"position": pos.Seconds()}
	return c.post(ctx, "/seek", body, nil)
}

// SetVolume sets the output volume. vol is clamped to [0,1].
func (c *Controller) SetVolume(ctx context.Context, vol float64) error {
	if vol < 0 {
		vol = 0
	}
	if vol > 1 {
		vol = 1
	}
	body := map[string]any{"volume": vol}
	return c.post(ctx, "/volume", body, nil)
}

// State is the subset of Cider's now-playing information cliamp mirrors.
type State struct {
	Title    string
	Artist   string
	Album    string
	Position time.Duration
	Duration time.Duration
	Playing  bool
}

// nowPlayingResponse models Cider's /now-playing payload. Cider nests the
// track under "info"; times are reported in seconds as floats.
type nowPlayingResponse struct {
	Info struct {
		Name                 string  `json:"name"`
		ArtistName           string  `json:"artistName"`
		AlbumName            string  `json:"albumName"`
		DurationInMillis     float64 `json:"durationInMillis"`
		CurrentPlaybackTime  float64 `json:"currentPlaybackTime"`
		RemainingTime        float64 `json:"remainingTime"`
		CurrentPlaybackState int     `json:"currentPlaybackState"`
	} `json:"info"`
}

// NowPlaying returns Cider's current playback state.
func (c *Controller) NowPlaying(ctx context.Context) (State, error) {
	var resp nowPlayingResponse
	if err := c.get(ctx, "/now-playing", &resp); err != nil {
		return State{}, err
	}
	info := resp.Info
	st := State{
		Title:    info.Name,
		Artist:   info.ArtistName,
		Album:    info.AlbumName,
		Position: secondsToDuration(info.CurrentPlaybackTime),
		// durationInMillis is Apple's field name but Cider reports ms here.
		Duration: time.Duration(info.DurationInMillis) * time.Millisecond,
		// Apple's playback states: 2 = playing, 3 = paused.
		Playing: info.CurrentPlaybackState == 2,
	}
	return st, nil
}

// Ping reports whether a Cider instance is reachable and authorized.
func (c *Controller) Ping(ctx context.Context) error {
	return c.get(ctx, "/now-playing", &nowPlayingResponse{})
}

func (c *Controller) post(ctx context.Context, path string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	return c.do(ctx, http.MethodPost, path, reader, out)
}

func (c *Controller) get(ctx context.Context, path string, out any) error {
	return c.do(ctx, http.MethodGet, path, nil, out)
}

func (c *Controller) do(ctx context.Context, method, path string, body io.Reader, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.base+playbackBase+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if c.token != "" {
		req.Header.Set("apitoken", c.token)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("cider: %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("cider: unauthorized (check api_token; enable external access in Cider)")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("cider: %s %s: %s: %s", method, path, resp.Status, string(msg))
	}

	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func pluralType(kind string) string {
	switch kind {
	case "song":
		return "songs"
	case "album":
		return "albums"
	case "playlist":
		return "playlists"
	case "":
		return "songs"
	default:
		// Already plural or an unknown type; pass through.
		return kind
	}
}

func secondsToDuration(s float64) time.Duration {
	return time.Duration(s * float64(time.Second))
}
