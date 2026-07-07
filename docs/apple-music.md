# Apple Music

Browse and play your Apple Music library, playlists, and the full Apple Music
catalog (via search). Requires an active Apple Music subscription and `yt-dlp`.

## How it works

Apple Music's full-quality streams are FairPlay-protected and cannot be
decoded outside Apple's own players. This provider therefore uses the Apple
Music API for your library, playlists and search, and plays each track through
cliamp's existing yt-dlp pipeline by resolving it on YouTube at play time
(`ytsearch1:Artist - Title` — the same mechanism as `cliamp search`). Metadata
(title, artist, album, duration, genre, year) comes from Apple; audio comes
from YouTube's top match.

The API developer token is scraped automatically from the Apple Music web
player and cached until it expires — no Apple Developer account needed. You
only supply your **media user token**, which proves you are signed in.

## Setup

1. Open [music.apple.com](https://music.apple.com) in a Chromium-based browser
   and sign in with your Apple ID.
2. Open DevTools (F12) → **Application** tab → **Cookies** →
   `https://music.apple.com`.
3. Copy the value of the `media-user-token` cookie.
4. Add it to `~/.config/cliamp/config.toml`:

```toml
[applemusic]
media_user_token = "PASTE_COOKIE_VALUE_HERE"
```

Restart cliamp. Apple Music appears in the SRC selector; press Tab to focus
it and browse your playlists. A virtual **Library Songs** playlist exposes
your entire song library alongside your real playlists.

## Options

```toml
[applemusic]
media_user_token = "..."   # required — media-user-token cookie
enabled = true             # set false to hide the provider without removing tokens
developer_token = "..."    # optional — your own MusicKit developer token
                           # (skips web-player scraping; needs an Apple Developer account)
storefront = "us"          # optional — override storefront auto-discovery
```

## Notes

- The media user token expires every few months. When library requests start
  failing with 403, grab a fresh cookie the same way.
- Since audio resolves through YouTube search, very obscure tracks can
  occasionally mismatch. Title/artist metadata shown in cliamp is always
  Apple's.
- Catalog search (the search overlay) searches all of Apple Music, not just
  your library.
