package applemusic

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/bjarneo/cliamp/internal/appdir"
)

const webPlayerURL = "https://music.apple.com"

var (
	assetRe = regexp.MustCompile(`/assets/index[^"']*?\.js`)
	jwtRe   = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}`)
)

func tokenCachePath() string {
	dir, err := appdir.Dir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "applemusic_token.json")
}

type cachedToken struct {
	Token   string    `json:"token"`
	Expires time.Time `json:"expires"`
}

func loadCachedToken() string {
	path := tokenCachePath()
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var ct cachedToken
	if err := json.Unmarshal(data, &ct); err != nil {
		return ""
	}
	// Refuse tokens within a day of expiry so long sessions don't die mid-play.
	if time.Until(ct.Expires) < 24*time.Hour {
		return ""
	}
	return ct.Token
}

func saveCachedToken(token string, expires time.Time) {
	path := tokenCachePath()
	if path == "" {
		return
	}
	data, err := json.Marshal(cachedToken{Token: token, Expires: expires})
	if err != nil {
		return
	}
	_ = os.WriteFile(path, data, 0o600)
}

// jwtExpiry decodes the exp claim of a JWT without verifying the signature.
// The developer token is public and only used to authenticate to Apple; we
// only need to know when to re-scrape it.
func jwtExpiry(token string) (time.Time, error) {
	parts := regexp.MustCompile(`\.`).Split(token, -1)
	if len(parts) != 3 {
		return time.Time{}, fmt.Errorf("not a JWT")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return time.Time{}, err
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return time.Time{}, err
	}
	if claims.Exp == 0 {
		return time.Time{}, fmt.Errorf("no exp claim")
	}
	return time.Unix(claims.Exp, 0), nil
}

// scrapeDeveloperToken extracts the web player's developer token (an ES256
// JWT embedded in the music.apple.com JavaScript bundle).
func scrapeDeveloperToken(hc *http.Client) (string, error) {
	page, err := fetch(hc, webPlayerURL+"/us/browse")
	if err != nil {
		return "", fmt.Errorf("fetch web player: %w", err)
	}

	assets := assetRe.FindAllString(page, -1)
	if len(assets) == 0 {
		return "", fmt.Errorf("no asset bundles found on web player page")
	}

	seen := map[string]bool{}
	for _, asset := range assets {
		if seen[asset] {
			continue
		}
		seen[asset] = true
		js, err := fetch(hc, webPlayerURL+asset)
		if err != nil {
			continue
		}
		for _, cand := range jwtRe.FindAllString(js, -1) {
			exp, err := jwtExpiry(cand)
			if err != nil || time.Until(exp) < 24*time.Hour {
				continue
			}
			saveCachedToken(cand, exp)
			return cand, nil
		}
	}
	return "", fmt.Errorf("no developer token found in web player bundles")
}

func fetch(hc *http.Client, url string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", browserUA)
	resp, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	if err != nil {
		return "", err
	}
	return string(body), nil
}
