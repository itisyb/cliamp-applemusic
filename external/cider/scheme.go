package cider

import "strings"

// SchemePrefix marks track paths that route to Cider instead of the local
// audio pipeline.
const SchemePrefix = "cider:"

// TrackPath encodes an Apple Music item as a cider: URI, e.g.
// "cider:song:697195462". The dispatch engine recognizes this scheme and hands
// playback to Cider.
func TrackPath(id, kind string) string {
	if kind == "" {
		kind = "song"
	}
	return SchemePrefix + kind + ":" + id
}

// ParseTrackPath extracts the id and kind from a cider: URI produced by
// TrackPath. ok is false for any other path.
func ParseTrackPath(path string) (id, kind string, ok bool) {
	if !strings.HasPrefix(path, SchemePrefix) {
		return "", "", false
	}
	rest := path[len(SchemePrefix):]
	i := strings.IndexByte(rest, ':')
	if i <= 0 || i == len(rest)-1 {
		return "", "", false
	}
	return rest[i+1:], rest[:i], true
}

// IsTrackPath reports whether path is a cider: track URI.
func IsTrackPath(path string) bool {
	_, _, ok := ParseTrackPath(path)
	return ok
}
