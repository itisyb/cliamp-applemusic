# Apple Music

Browse and play your Apple Music library, playlists, and the full Apple Music
catalog (via search). Requires an active Apple Music subscription.

## How it works

Apple Music's full-quality streams are FairPlay-protected and cannot be decoded
outside Apple's own players, so this provider never streams protected audio
directly. It uses the Apple Music API for your library, playlists and search,
and offers two playback backends selected with `playback` in config:

- **youtube** (default) — resolves each track through cliamp's existing yt-dlp
  pipeline on YouTube at play time (`ytsearch1:Artist - Title`, the same
  mechanism as `cliamp search`). Full songs, huge coverage; audio is YouTube's
  top match rather than Apple's stream. Needs `yt-dlp`.
- **cider** — hands playback to a running [Cider](https://cider.sh) instance
  (a licensed third-party Apple Music player) over its local RPC API, for
  genuine full-quality Apple Music audio. cliamp becomes the remote / now-playing
  UI. See [Cider mode](#cider-mode).

In both cases the metadata shown (title, artist, album, duration, genre, year)
comes from Apple.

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
playback = "youtube"       # "youtube" (default) or "cider"
developer_token = "..."    # optional — your own MusicKit developer token
                           # (skips web-player scraping; needs an Apple Developer account)
storefront = "us"          # optional — override storefront auto-discovery
```

## Cider mode

With `playback = "cider"`, cliamp drives a running [Cider](https://cider.sh)
instance instead of resolving tracks on YouTube. Cider performs the licensed
Apple Music playback (real full-quality audio); cliamp sends it the track to
play and mirrors its now-playing state, position, and transport controls
(play/pause, seek, next/previous, volume, stop). No DRM is touched — Cider is
the player, cliamp is the remote.

**Setup:**

1. Install and sign in to Cider (`yay -S cider` for the free v1 fork, or
   Cider 2 from [cider.sh](https://cider.sh)).
2. In Cider, open **Settings → Connectivity → Manage External Application
   Access**, enable the RPC server, and generate an API token (or disable auth).
3. Add to `~/.config/cliamp/config.toml`:

```toml
[applemusic]
media_user_token = "..."
playback = "cider"

[cider]
api_token = "PASTE_CIDER_API_TOKEN"   # omit if you disabled auth in Cider
base_url = "http://localhost:10767"   # optional — this is the default
```

Start Cider, then start cliamp. Selecting an Apple Music track sends it to
Cider for playback. If cliamp can't reach Cider on startup it prints a warning;
make sure Cider is running with its RPC server enabled.

**Limitations of Cider mode:**

- Cider must be running. cliamp does not launch it.
- The spectrum visualizer stays idle — cliamp never sees Cider's audio samples.
- cliamp's own EQ and playback-speed controls don't apply (Cider owns the
  audio). Volume, seek, and transport do route to Cider.

## Notes

- The media user token expires every few months. When library requests start
  failing with 403, grab a fresh cookie the same way.
- Since audio resolves through YouTube search, very obscure tracks can
  occasionally mismatch. Title/artist metadata shown in cliamp is always
  Apple's.
- Catalog search (the search overlay) searches all of Apple Music, not just
  your library.
