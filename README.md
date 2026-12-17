# YT Music Player

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/readme-hero-dark.jpg">
  <img src="docs/images/readme-hero-light.jpg" alt="YT Music Player's home page, and ytm in a terminal beside it showing the same song and queue">
</picture>

A lightweight YouTube Music desktop player for macOS, Linux and Windows: native, GPU-drawn UI in Go with [MyGo](https://mygo.egoist.dev), no Electron, no webview but the sign-in window, about 65 MB of memory, no frames drawn when idle. Browse, search, play, and let it keep playing in the background when the window closes.

> **This is a fork.** The app is [xlanstar's](https://github.com/xlanstar/yt-music-player) — all of it. This fork simply adds **local audio playback** on top, because I wanted my own files in the same player I already used for YouTube Music. Upstream keeps flowing in. See [About this fork](#about-this-fork).

> Not affiliated with YouTube or Google.

## Local music

The sidebar's **Local** page shows the albums and folders of audio files on your own disk, and plays them at their full resolution — a 24-bit/96 kHz FLAC plays as it is, read straight from the file, not streamed or resampled. Point it at your folders in `local.json` in the app's config folder (`%AppData%\yt-music-player` on Windows, `~/Music` to start), then hit the refresh on the page. Cover art comes from the files themselves.

## Install

**Windows** (this fork): download `yt-music-player-setup-0.6.1-amd64.exe` from [Releases](../../releases) and run it. The app then self-updates from this repository's own channel. Builds aren't code-signed: in SmartScreen, choose *More info → Run anyway*.

**macOS and Linux**: unchanged by the fork — install from [upstream](https://github.com/xlanstar/yt-music-player) (`brew install --cask xlanstar/tap/yt-music-player`, the `.dmg`, the `.deb`/`.rpm`, or the install script in its README).

## About this fork

A maintained fork of [xlanstar/yt-music-player](https://github.com/xlanstar/yt-music-player) that adds local audio playback and nothing more. A weekly GitHub Actions job merges upstream's `main` in, runs the test suite as a regression gate, builds, and publishes; a failed merge or test never publishes, so the last good release and every installed app stay as they are. The app self-updates from this repository's releases (`custom-vX.Y.Z` tags), and your music, settings, playlists and sign-in live in the config directory and survive every update. Details: [docs/fork-maintenance.md](docs/fork-maintenance.md).

### A note to @xlanstar

If you see this: the local player is yours to take. I'd be genuinely happy if you pulled the code into the original repo and built on it yourself — it's MIT-licensed like everything else here, and the app was always going to be better with it. The fork exists because I wanted the feature now, not as a claim on anything.

## License

[MIT](LICENSE)