package applemusic

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/bjarneo/cliamp/applog"
)

const (
	apiBase   = "https://api.music.apple.com"
	browserUA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36"

	// Apple caps limit at 100 for library endpoints and 25 for search.
	libraryPageSize = 100
	searchLimit     = 25
)

type client struct {
	http      *http.Client
	userToken string

	mu         sync.Mutex
	devToken   string // configured override or scraped web-player token
	configured bool   // true when devToken came from config (never re-scraped)
	storefront string
}

func newClient(mediaUserToken, developerToken, storefront string) *client {
	return &client{
		http:       &http.Client{Timeout: 30 * time.Second},
		userToken:  mediaUserToken,
		devToken:   developerToken,
		configured: developerToken != "",
		storefront: storefront,
	}
}

func (c *client) developerToken() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.devToken != "" {
		return c.devToken, nil
	}
	if tok := loadCachedToken(); tok != "" {
		c.devToken = tok
		return tok, nil
	}
	tok, err := scrapeDeveloperToken(c.http)
	if err != nil {
		return "", err
	}
	applog.Info("applemusic: scraped developer token from web player")
	c.devToken = tok
	return tok, nil
}

// invalidateDevToken drops a scraped token so the next request re-scrapes.
// Configured tokens are left alone; if those go stale it's on the user.
func (c *client) invalidateDevToken() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.configured {
		c.devToken = ""
		if path := tokenCachePath(); path != "" {
			_ = os.Remove(path)
		}
	}
}

// getJSON performs an authenticated GET against the Apple Music API and
// decodes the response into out. On 401 with a scraped developer token it
// re-scrapes once and retries, since the web player rotates its token.
func (c *client) getJSON(path string, out any) error {
	err := c.getJSONOnce(path, out)
	if err == nil {
		return nil
	}
	var se *statusError
	if asStatusError(err, &se) && se.code == http.StatusUnauthorized && !c.configured {
		c.invalidateDevToken()
		return c.getJSONOnce(path, out)
	}
	return err
}

type statusError struct {
	code int
	msg  string
}

func (e *statusError) Error() string { return e.msg }

func asStatusError(err error, target **statusError) bool {
	se, ok := err.(*statusError)
	if ok {
		*target = se
	}
	return ok
}

func (c *client) getJSONOnce(path string, out any) error {
	devToken, err := c.developerToken()
	if err != nil {
		return fmt.Errorf("applemusic: developer token: %w", err)
	}

	req, err := http.NewRequest(http.MethodGet, apiBase+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+devToken)
	req.Header.Set("Media-User-Token", c.userToken)
	req.Header.Set("Origin", webPlayerURL)
	req.Header.Set("User-Agent", browserUA)

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("applemusic: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		// Apple returns 404 for empty collections (e.g. a playlist with no
		// tracks). Callers treat an empty page as "no items".
		return nil
	default:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return &statusError{
			code: resp.StatusCode,
			msg:  fmt.Sprintf("applemusic: GET %s: %s: %s", path, resp.Status, string(body)),
		}
	}

	return json.NewDecoder(resp.Body).Decode(out)
}

// Storefront returns the signed-in user's storefront (e.g. "us"), fetching
// and caching it on first use.
func (c *client) Storefront() (string, error) {
	c.mu.Lock()
	sf := c.storefront
	c.mu.Unlock()
	if sf != "" {
		return sf, nil
	}

	var resp pagedResponse
	if err := c.getJSON("/v1/me/storefront", &resp); err != nil {
		return "", err
	}
	if len(resp.Data) == 0 {
		return "", fmt.Errorf("applemusic: no storefront for account (is media_user_token valid?)")
	}
	sf = resp.Data[0].ID

	c.mu.Lock()
	c.storefront = sf
	c.mu.Unlock()
	return sf, nil
}

// resource is a generic Apple Music API resource; only the attributes the
// provider maps onto playlist.Track / PlaylistInfo are decoded.
type resource struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	Attributes struct {
		Name             string   `json:"name"`
		ArtistName       string   `json:"artistName"`
		AlbumName        string   `json:"albumName"`
		DurationInMillis int      `json:"durationInMillis"`
		ReleaseDate      string   `json:"releaseDate"`
		GenreNames       []string `json:"genreNames"`
		TrackNumber      int      `json:"trackNumber"`
		PlayParams       struct {
			ID        string `json:"id"`
			Kind      string `json:"kind"`
			CatalogID string `json:"catalogId"`
			IsLibrary bool   `json:"isLibrary"`
		} `json:"playParams"`
	} `json:"attributes"`
}

// catalogPlayParams returns the id/kind usable to play this item in a catalog
// player like Cider, preferring the catalog id when the resource is a library
// item (whose primary id is a non-playable library id such as "i.xxxx").
func (r resource) catalogPlayParams() (id, kind string) {
	pp := r.Attributes.PlayParams
	kind = pp.Kind
	if kind == "" {
		kind = "song"
	}
	switch {
	case pp.CatalogID != "":
		return pp.CatalogID, kind
	case pp.ID != "":
		return pp.ID, kind
	default:
		return r.ID, kind
	}
}

type pagedResponse struct {
	Data []resource `json:"data"`
	Next string     `json:"next"`
}

// getAllPages follows the API's next links until the collection is exhausted.
func (c *client) getAllPages(path string) ([]resource, error) {
	sep := "?"
	if containsQuery(path) {
		sep = "&"
	}
	next := path + sep + "limit=" + strconv.Itoa(libraryPageSize)

	var all []resource
	for next != "" {
		var page pagedResponse
		if err := c.getJSON(next, &page); err != nil {
			return nil, err
		}
		if len(page.Data) == 0 {
			break
		}
		all = append(all, page.Data...)
		next = page.Next
	}
	return all, nil
}

func (c *client) libraryPlaylists() ([]resource, error) {
	return c.getAllPages("/v1/me/library/playlists")
}

func (c *client) libraryPlaylistTracks(id string) ([]resource, error) {
	return c.getAllPages("/v1/me/library/playlists/" + url.PathEscape(id) + "/tracks")
}

func (c *client) librarySongs() ([]resource, error) {
	return c.getAllPages("/v1/me/library/songs")
}

func (c *client) searchCatalogSongs(query string, limit int) ([]resource, error) {
	sf, err := c.Storefront()
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > searchLimit {
		limit = searchLimit
	}
	var resp struct {
		Results struct {
			Songs struct {
				Data []resource `json:"data"`
			} `json:"songs"`
		} `json:"results"`
	}
	path := "/v1/catalog/" + url.PathEscape(sf) + "/search?types=songs&limit=" +
		strconv.Itoa(limit) + "&term=" + url.QueryEscape(query)
	if err := c.getJSON(path, &resp); err != nil {
		return nil, err
	}
	return resp.Results.Songs.Data, nil
}

func containsQuery(path string) bool {
	for _, c := range path {
		if c == '?' {
			return true
		}
	}
	return false
}
