package applemusic

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func TestSearchPath(t *testing.T) {
	cases := []struct {
		artist, title, want string
	}{
		{"Daft Punk", "Around the World", "ytsearch1:Daft Punk - Around the World"},
		{"", "Around the World", "ytsearch1:Around the World"},
		{"Daft Punk", "", "ytsearch1:Daft Punk"},
		{"  Daft Punk ", " One More Time ", "ytsearch1:Daft Punk - One More Time"},
	}
	for _, c := range cases {
		if got := searchPath(c.artist, c.title); got != c.want {
			t.Errorf("searchPath(%q, %q) = %q, want %q", c.artist, c.title, got, c.want)
		}
	}
}

func TestParseYear(t *testing.T) {
	if got := parseYear("1997"); got != 1997 {
		t.Errorf("parseYear(1997) = %d", got)
	}
	if got := parseYear("19x7"); got != 0 {
		t.Errorf("parseYear(19x7) = %d, want 0", got)
	}
}

func TestJWTExpiry(t *testing.T) {
	exp := time.Now().Add(90 * 24 * time.Hour).Unix()
	payload, _ := json.Marshal(map[string]int64{"exp": exp})
	token := fmt.Sprintf("%s.%s.%s",
		base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"ES256"}`)),
		base64.RawURLEncoding.EncodeToString(payload),
		base64.RawURLEncoding.EncodeToString([]byte("sig")))

	got, err := jwtExpiry(token)
	if err != nil {
		t.Fatalf("jwtExpiry: %v", err)
	}
	if got.Unix() != exp {
		t.Errorf("jwtExpiry = %v, want %v", got.Unix(), exp)
	}

	if _, err := jwtExpiry("not-a-jwt"); err == nil {
		t.Error("jwtExpiry accepted a non-JWT string")
	}
}

func TestNewRequiresUserToken(t *testing.T) {
	if p := New(Config{}); p != nil {
		t.Error("New without media user token should return nil")
	}
	if p := New(Config{MediaUserToken: "x"}); p == nil {
		t.Error("New with media user token returned nil")
	}
}
