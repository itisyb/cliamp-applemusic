package main

import (
	"context"
	"math"
	"sync"
	"time"

	"github.com/bjarneo/cliamp/applog"
	"github.com/bjarneo/cliamp/external/cider"
	"github.com/bjarneo/cliamp/player"
)

// dispatchEngine wraps the real audio engine and a Cider controller, routing
// each Engine call to whichever backend owns the currently active track. Tracks
// whose path uses the cider: scheme are handed to Cider (which performs
// licensed Apple Music playback); everything else goes to the embedded local
// engine. The embedded Engine supplies every method by default; the methods
// below override only those that must be Cider-aware when a remote track is
// active.
//
// This is the single integration point for Cider: because ui/model programs
// against player.Engine, no model code changes are needed.
type dispatchEngine struct {
	player.Engine // embedded local engine; default for all methods

	cider *cider.Controller

	mu         sync.Mutex
	remote     bool        // true while a cider: track is active
	state      cider.State // last polled Cider state
	knownDur   time.Duration
	pollCancel context.CancelFunc
}

func newDispatchEngine(local player.Engine, c *cider.Controller) *dispatchEngine {
	return &dispatchEngine{Engine: local, cider: c}
}

const drainSlack = 800 * time.Millisecond

func (d *dispatchEngine) Play(path string, knownDuration time.Duration) error {
	id, kind, ok := cider.ParseTrackPath(path)
	if !ok {
		d.leaveRemote()
		return d.Engine.Play(path, knownDuration)
	}

	// Silence any local audio and hand off to Cider.
	d.Engine.Stop()

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	if err := d.cider.PlayItem(ctx, cider.PlayParams{ID: id, Kind: kind}); err != nil {
		return err
	}

	d.mu.Lock()
	d.remote = true
	d.knownDur = knownDuration
	d.state = cider.State{Duration: knownDuration, Playing: true}
	d.mu.Unlock()

	d.startPoll()
	return nil
}

// leaveRemote stops the poller and marks local playback active. It does not
// stop Cider — the user may still be listening while cliamp plays something
// local; explicit Stop() handles teardown.
func (d *dispatchEngine) leaveRemote() {
	d.mu.Lock()
	d.remote = false
	cancel := d.pollCancel
	d.pollCancel = nil
	d.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (d *dispatchEngine) startPoll() {
	d.mu.Lock()
	if d.pollCancel != nil {
		d.pollCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.pollCancel = cancel
	d.mu.Unlock()

	go func() {
		ticker := time.NewTicker(700 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				st, err := d.cider.NowPlaying(ctx)
				if err != nil {
					applog.Debug("cider: poll: %v", err)
					continue
				}
				d.mu.Lock()
				if st.Duration <= 0 {
					st.Duration = d.knownDur
				}
				d.state = st
				d.mu.Unlock()
			}
		}
	}()
}

func (d *dispatchEngine) isRemote() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.remote
}

func (d *dispatchEngine) Stop() {
	if d.isRemote() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = d.cider.Stop(ctx)
		cancel()
	}
	d.leaveRemote()
	d.Engine.Stop()
}

func (d *dispatchEngine) TogglePause() {
	if !d.isRemote() {
		d.Engine.TogglePause()
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := d.cider.PlayPause(ctx); err != nil {
		applog.Warn("cider: playpause: %v", err)
		return
	}
	d.mu.Lock()
	d.state.Playing = !d.state.Playing
	d.mu.Unlock()
}

func (d *dispatchEngine) Seek(pos time.Duration) error {
	if !d.isRemote() {
		return d.Engine.Seek(pos)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := d.cider.Seek(ctx, pos); err != nil {
		return err
	}
	d.mu.Lock()
	d.state.Position = pos
	d.mu.Unlock()
	return nil
}

func (d *dispatchEngine) IsPlaying() bool {
	if d.isRemote() {
		return true
	}
	return d.Engine.IsPlaying()
}

func (d *dispatchEngine) IsPaused() bool {
	d.mu.Lock()
	remote, playing := d.remote, d.state.Playing
	d.mu.Unlock()
	if remote {
		return !playing
	}
	return d.Engine.IsPaused()
}

func (d *dispatchEngine) Position() time.Duration {
	d.mu.Lock()
	remote, pos := d.remote, d.state.Position
	d.mu.Unlock()
	if remote {
		return pos
	}
	return d.Engine.Position()
}

func (d *dispatchEngine) Duration() time.Duration {
	d.mu.Lock()
	remote, dur := d.remote, d.state.Duration
	d.mu.Unlock()
	if remote {
		return dur
	}
	return d.Engine.Duration()
}

func (d *dispatchEngine) PositionAndDuration() (time.Duration, time.Duration) {
	d.mu.Lock()
	remote, pos, dur := d.remote, d.state.Position, d.state.Duration
	d.mu.Unlock()
	if remote {
		return pos, dur
	}
	return d.Engine.PositionAndDuration()
}

// Drained reports track end so the model advances its own playlist. Cider only
// ever has the single item we queued, so we detect completion by position
// reaching duration.
func (d *dispatchEngine) Drained() bool {
	d.mu.Lock()
	remote, st := d.remote, d.state
	d.mu.Unlock()
	if !remote {
		return d.Engine.Drained()
	}
	return st.Duration > 0 && st.Position >= st.Duration-drainSlack && !st.Playing
}

func (d *dispatchEngine) Seekable() bool {
	if d.isRemote() {
		return true
	}
	return d.Engine.Seekable()
}

func (d *dispatchEngine) SetVolume(db float64) {
	// Keep the local engine's volume in sync so Volume()/the UI stay correct,
	// and mirror it to Cider when a remote track is active.
	d.Engine.SetVolume(db)
	if d.isRemote() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = d.cider.SetVolume(ctx, dbToLinear(db))
		cancel()
	}
}

// SamplesInto yields no samples for remote playback — cliamp never sees Cider's
// audio, so the visualizer stays idle during Apple Music playback.
func (d *dispatchEngine) SamplesInto(dst []float64) int {
	if d.isRemote() {
		return 0
	}
	return d.Engine.SamplesInto(dst)
}

// Preload is a no-op for cider: paths; Cider manages its own buffering. Local
// preload (gapless) is unaffected.
func (d *dispatchEngine) Preload(path string, knownDuration time.Duration) error {
	if cider.IsTrackPath(path) {
		return nil
	}
	return d.Engine.Preload(path, knownDuration)
}

// Close stops the poller only. The underlying local engine's lifecycle is
// owned by the caller (main defers its Close), so we don't close it twice.
func (d *dispatchEngine) Close() {
	d.leaveRemote()
}

// dbToLinear converts a decibel gain to a 0..1 amplitude for Cider's volume
// endpoint. 0 dB maps to full scale; anything at or below -60 dB maps to 0.
func dbToLinear(db float64) float64 {
	if db <= -60 {
		return 0
	}
	lin := math.Pow(10, db/20)
	if lin > 1 {
		lin = 1
	}
	if lin < 0 {
		lin = 0
	}
	return lin
}
