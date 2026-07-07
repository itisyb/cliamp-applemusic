package applemusic

import (
	"net/http"
	"os"
	"testing"
	"time"
)

// TestScrapeDeveloperTokenLive hits music.apple.com for real. Opt-in via
// CLIAMP_APPLEMUSIC_LIVE=1 so CI and offline runs stay hermetic.
func TestScrapeDeveloperTokenLive(t *testing.T) {
	if os.Getenv("CLIAMP_APPLEMUSIC_LIVE") == "" {
		t.Skip("set CLIAMP_APPLEMUSIC_LIVE=1 to run")
	}
	hc := &http.Client{Timeout: 30 * time.Second}
	tok, err := scrapeDeveloperToken(hc)
	if err != nil {
		t.Fatalf("scrapeDeveloperToken: %v", err)
	}
	exp, err := jwtExpiry(tok)
	if err != nil {
		t.Fatalf("scraped token is not a JWT: %v", err)
	}
	t.Logf("scraped developer token (len=%d) valid until %s", len(tok), exp.Format(time.RFC3339))
}
