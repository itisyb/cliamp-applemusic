// Package applemusic provides an Apple Music library provider.
//
// Apple Music's full-quality streams are FairPlay-protected and cannot be
// decoded outside Apple's own players, so this provider does not stream from
// Apple directly. Instead it uses the Apple Music API for the user's library,
// playlists and catalog search, and emits tracks with yt-dlp search paths
// (ytsearch1:artist - title) so playback resolves through YouTube at play
// time — the same pipeline cliamp already uses for `cliamp search`.
//
// Authentication follows the Qobuz provider's pattern of scraping the web
// player: the developer token (a public JWT) is extracted from the
// music.apple.com JavaScript bundle and cached on disk until it expires. The
// user supplies their media-user-token (a cookie set for music.apple.com when
// signed in) via [applemusic] media_user_token in config.toml; that token
// authorizes the /v1/me library endpoints.
package applemusic
