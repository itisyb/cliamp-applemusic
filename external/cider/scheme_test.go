package cider

import "testing"

func TestTrackPathRoundTrip(t *testing.T) {
	path := TrackPath("697195462", "song")
	if path != "cider:song:697195462" {
		t.Fatalf("TrackPath = %q", path)
	}
	id, kind, ok := ParseTrackPath(path)
	if !ok || id != "697195462" || kind != "song" {
		t.Fatalf("ParseTrackPath(%q) = %q,%q,%v", path, id, kind, ok)
	}
}

func TestTrackPathDefaultsKind(t *testing.T) {
	if got := TrackPath("1", ""); got != "cider:song:1" {
		t.Errorf("TrackPath empty kind = %q", got)
	}
}

func TestParseTrackPathRejects(t *testing.T) {
	for _, p := range []string{"ytsearch1:foo", "https://x", "cider:", "cider:song:", "cider::123", ""} {
		if _, _, ok := ParseTrackPath(p); ok {
			t.Errorf("ParseTrackPath(%q) unexpectedly ok", p)
		}
	}
}

func TestIsTrackPath(t *testing.T) {
	if !IsTrackPath("cider:album:42") {
		t.Error("expected true for album path")
	}
	if IsTrackPath("ytsearch1:x") {
		t.Error("expected false for ytsearch path")
	}
}
