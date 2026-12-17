# Building this fork on Windows (custom builds)

> **The supported way is the custom update channel** (see
> [docs/fork-maintenance.md](docs/fork-maintenance.md)): the *Custom release*
> workflow builds, signs and publishes `custom-vX.Y.Z` releases, and the
> installed app updates itself from them. The manual procedure below is only
> for local experiments and for the one-time bootstrap install.

The official releases are built by `go tool mygo build`, which stamps two things
the binaries need. A plain `go build` must stamp them by hand, or the app and
the daemon disagree and the app shows *"Can't reach the background player"* /
*"disconnected from ytmd"*:

- `github.com/egoist/mygo.production=1` — `mygo.IsDev()` (used by the app,
  `cmd/desktop`) reads it to pick the IPC socket. Without it the app dials
  `ytmd-dev.sock` while `ytmd` listens on `ytmd.sock`.
- `yt-music-player/internal/version.Version` — `version.IsDev()` (used by
  `ytmd` and `ytm`, `scripts/build.sh`) reads it. Unstamped, they treat the
  build as dev and suffix their files `-dev` too.

## Build (from the repo root, Git Bash)

```bash
export PATH="/c/Users/justi/AppData/Local/Programs/DevTools/Go/bin:$PATH"
VER=0.6.0-custom
LDF="-s -w -X yt-music-player/internal/version.Version=$VER"

# The app: needs the production stamp too.
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
  -ldflags "$LDF -H=windowsgui -X github.com/egoist/mygo.production=1" \
  -o build/desktop.exe ./cmd/desktop

# The daemon and the CLI: version stamp is enough.
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
  -ldflags "$LDF -H=windowsgui" -o build/ytmd.exe ./cmd/ytmd
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
  -ldflags "$LDF" -o build/ytm.exe ./cmd/ytm
```

## Install

Install dir: `C:\Users\justi\AppData\Local\Programs\YT Music Player\`
(`YT Music Player.exe`, `ytmd.exe`, `ytm.exe`).

```bash
taskkill //IM "YT Music Player.exe" //F; taskkill //IM ytmd.exe //F
sleep 2   # copying over a running exe fails with "Device or resource busy"
cp build/desktop.exe "/c/Users/justi/AppData/Local/Programs/YT Music Player/YT Music Player.exe"
cp build/ytmd.exe    "/c/Users/justi/AppData/Local/Programs/YT Music Player/ytmd.exe"
cp build/ytm.exe     "/c/Users/justi/AppData/Local/Programs/YT Music Player/ytm.exe"
cd "/c/Users/justi/AppData/Local/Programs/YT Music Player" && cmd //c start "" "YT Music Player.exe"
```

The app respawns `ytmd` if it dies (supervisor), so kill the app first when
restarting the daemon by hand.

## Verify

- `ytm status --json` — daemon reachable, queue intact.
- The app's Home page loads (no "disconnected from ytmd" banner).
- Sockets live in `%LocalAppData%\yt-music-player\` — there should be a
  `ytmd.sock`, and **no** `ytmd-dev.sock` unless something is genuinely a dev
  build.