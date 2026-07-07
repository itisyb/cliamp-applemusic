package applemusic

import (
	"context"
	"strings"
	"sync"

	"github.com/bjarneo/cliamp/external/cider"
	"github.com/bjarneo/cliamp/playlist"
)

// librarySongsID is the pseudo-playlist exposing the user's full song library.
const librarySongsID = "applemusic:library-songs"

// PlaybackYouTube resolves tracks via yt-dlp/YouTube; PlaybackCider hands
// playback to a running Cider instance for real Apple Music audio.
const (
	PlaybackYouTube = "youtube"
	PlaybackCider   = "cider"
)

// Config carries the [applemusic] settings from config.toml.
type Config struct {
	MediaUserToken string // required: media-user-token cookie from music.apple.com
	DeveloperToken string // optional: overrides web-player token scraping
	Storefront     string // optional: overrides storefront discovery (e.g. "us")
	Playback       string // PlaybackYouTube (default) or PlaybackCider
}

// Provider serves the user's Apple Music library. Depending on the configured
// playback mode, tracks resolve through the yt-dlp search pipeline
// (PlaybackYouTube) or are handed to Cider (PlaybackCider); see package doc.
type Provider struct {
	c     *client
	cider bool // true when playback routes to Cider

	mu         sync.Mutex
	playlists  []playlist.PlaylistInfo
	trackCache map[string][]playlist.Track
}

// New returns a Provider, or nil when no media user token is configured.
func New(cfg Config) *Provider {
	if cfg.MediaUserToken == "" {
		return nil
	}
	return &Provider{
		c:          newClient(cfg.MediaUserToken, cfg.DeveloperToken, cfg.Storefront),
		cider:      cfg.Playback == PlaybackCider,
		trackCache: make(map[string][]playlist.Track),
	}
}

func (p *Provider) Name() string { return "Apple Music" }

func (p *Provider) Playlists() ([]playlist.PlaylistInfo, error) {
	p.mu.Lock()
	if p.playlists != nil {
		cached := p.playlists
		p.mu.Unlock()
		return cached, nil
	}
	p.mu.Unlock()

	resources, err := p.c.libraryPlaylists()
	if err != nil {
		return nil, err
	}

	infos := []playlist.PlaylistInfo{{ID: librarySongsID, Name: "Library Songs"}}
	for _, r := range resources {
		name := r.Attributes.Name
		if name == "" {
			name = "Untitled"
		}
		infos = append(infos, playlist.PlaylistInfo{ID: r.ID, Name: name})
	}

	p.mu.Lock()
	p.playlists = infos
	p.mu.Unlock()
	return infos, nil
}

func (p *Provider) Tracks(playlistID string) ([]playlist.Track, error) {
	p.mu.Lock()
	if cached, ok := p.trackCache[playlistID]; ok {
		p.mu.Unlock()
		return cached, nil
	}
	p.mu.Unlock()

	var (
		resources []resource
		err       error
	)
	if playlistID == librarySongsID {
		resources, err = p.c.librarySongs()
	} else {
		resources, err = p.c.libraryPlaylistTracks(playlistID)
	}
	if err != nil {
		return nil, err
	}

	tracks := make([]playlist.Track, 0, len(resources))
	for _, r := range resources {
		tracks = append(tracks, p.toTrack(r))
	}

	p.mu.Lock()
	p.trackCache[playlistID] = tracks
	p.mu.Unlock()
	return tracks, nil
}

// SearchTracks implements provider.Searcher against the Apple Music catalog.
func (p *Provider) SearchTracks(ctx context.Context, query string, limit int) ([]playlist.Track, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	resources, err := p.c.searchCatalogSongs(query, limit)
	if err != nil {
		return nil, err
	}
	tracks := make([]playlist.Track, 0, len(resources))
	for _, r := range resources {
		tracks = append(tracks, p.toTrack(r))
	}
	return tracks, nil
}

// Refresh implements playlist.Refresher: drop caches so the next call
// re-fetches from the API.
func (p *Provider) Refresh() {
	p.mu.Lock()
	p.playlists = nil
	p.trackCache = make(map[string][]playlist.Track)
	p.mu.Unlock()
}

// toTrack maps an Apple Music song resource to a cliamp track. In Cider mode
// the path is a cider: URI carrying the catalog playParams; otherwise it is a
// yt-dlp search expression resolved at playback time.
func (p *Provider) toTrack(r resource) playlist.Track {
	a := r.Attributes
	meta := map[string]string{"applemusic.id": r.ID}
	path := searchPath(a.ArtistName, a.Name)
	if p.cider {
		id, kind := r.catalogPlayParams()
		path = cider.TrackPath(id, kind)
		meta["applemusic.catalog_id"] = id
		meta["applemusic.kind"] = kind
	}
	t := playlist.Track{
		Path:         path,
		Title:        a.Name,
		Artist:       a.ArtistName,
		Album:        a.AlbumName,
		TrackNumber:  a.TrackNumber,
		DurationSecs: a.DurationInMillis / 1000,
		ProviderMeta: meta,
	}
	if len(a.GenreNames) > 0 {
		t.Genre = a.GenreNames[0]
	}
	if len(a.ReleaseDate) >= 4 {
		if y := parseYear(a.ReleaseDate[:4]); y > 0 {
			t.Year = y
		}
	}
	return t
}

func searchPath(artist, title string) string {
	query := strings.TrimSpace(strings.TrimSpace(artist) + " - " + strings.TrimSpace(title))
	query = strings.Trim(query, "- ")
	return "ytsearch1:" + query
}

func parseYear(s string) int {
	y := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0
		}
		y = y*10 + int(c-'0')
	}
	return y
}
