# Maintaining this fork

This fork keeps everything upstream (`xlanstar/yt-music-player`) has and adds
our own features on top — local music playback at full resolution, cover art
from local files, the full queue in the now-playing panel, and the Windows
path fixes. It also runs **its own update channel**, so the installed app
keeps receiving updates forever, from us.

## How the custom update channel works

The app's updater is configuration, not code: `mygo build` stamps
`updates.publicKey` and the update feed URL from `mygo.json` into the binary,
and the app then checks the feed daily, verifies the ed25519 signature of
what it downloads, and replaces only the files in its own install folder
(`%LOCALAPPDATA%\Programs\YT Music Player`). Everything else — settings,
playlists, sign-in, the local library index in `%AppData%\yt-music-player` —
lives outside that folder and is never touched.

`mygo.json` points the channel at this repo:

```json
"updates": {
  "publicKey": "zGB9FU60DbF1ugVgea1Jv/gH1VXAFArm7igJk5oJJb0=",
  "github": "Justeck/yt-music-player",
  "tagPrefix": "custom-v"
}
```

- The feed is this repo's releases tagged `custom-vX.Y.Z` (found through the
  GitHub API, since the prefix is not `v`).
- The private half of the key lives only in the GitHub Actions secret
  `MYGO_UPDATER_PRIVATE_KEY` (and a backup copy off-PC). **Back it up**: a
  lost key means no future signed update can be published.
- `tagPrefix: custom-v` also keeps upstream's own `release.yml` (triggered
  by `v*` tags) from firing on our tags.

## The workflow (`.github/workflows/custom-release.yml`)

Runs Mondays 05:23 UTC, or on demand (`workflow_dispatch`, with a `force`
input to build even when upstream has not moved). One blocking job on
Ubuntu does:

1. **Sync** — fetch `upstream/main` and merge it into the branch the workflow
   runs on. Nothing new and not forced → exit quietly.
2. **Version** — `scripts/custom-release.sh version`: one patch above the
   higher of the version in `mygo.json` and the highest existing
   `custom-vX.Y.Z` release.
3. **Stamp** — `scripts/custom-release.sh stamp`: bumps `mygo.json` and rolls
   the CHANGELOG's *Unreleased* section into a new version section.
4. **Regression gate** — `go test ./...`, skipping four tests
   (`TestBudgetFrames`, `TestBudgetInteractions`, `TestLayoutArrangements`,
   `TestLyricsWrapCentered`) whose pixel-exact layout and per-frame
   allocation assertions were tuned against macOS font metrics and only ever
   pass on macOS or Windows — upstream's CI runs every Go test on macOS, so
   these have never been validated on Linux. Everything else gates.
5. **Commit, tag, push** the branch and the `custom-vX.Y.Z` tag.
6. **Build** — `scripts/build.sh -platform windows/amd64,windows/arm64
   -upload`: signs the update archives and manifests, creates the draft
   release, uploads the assets. Ubuntu's NSIS builds the Windows installers,
   as upstream's release workflow does.
7. **Publish** — `gh release edit custom-vX.Y.Z --draft=false`.

A second, **non-blocking** job then re-runs the entire suite, unskipped, on
macOS — the environment the four skipped tests were tuned for. A red X there
is a signal to look, not a reason to hold back a release; the macOS arm64
runner pool is often queued, and a job that never gets a runner is not a
code problem.

**Failure safety**: every step after the merge happens *before* anything is
published, so a merge conflict, a failing test, or a broken build leaves the
existing release — and every installed app — untouched. The final step opens
an issue titled *Custom release failed* with a link to the run (this needs
the repo's Issues enabled — they are).

## Upstream workflows on this fork

Upstream ships three workflows; here is how each behaves here:

- **`ci.yml` — disabled on this fork.** It runs prek lint plus four race-detector
  test jobs, all on macOS arm64, on every push and on a weekly Monday schedule.
  The fork's macOS arm64 runner pool frequently fails to acquire runners
  (15–19 minute queues ending in "not acquired by Runner"), so it failed on
  every push and emailed a *Run failed* notification each time. The disable is
  a fork-level setting (Actions → workflow → *Disable*), not a file edit, so
  upstream merges keep the file and the disable persists. Our own
  `custom-release.yml` carries the release gate (Ubuntu, four font-metric
  skips) plus the non-blocking macOS full suite, so test coverage is not lost —
  only the per-push lint/race runs. Re-enable it if ever wanted:
  `gh api -X PUT repos/Justeck/yt-music-player/actions/workflows/458192409/enable`
  (or via the Actions tab). Note the weekly schedule would resume with it too.
- **`release.yml` — active, dormant.** Triggered only by `v*` tags; our
  releases use the `custom-v*` prefix, so it never fires.
- **`website.yml` — active.** Ubuntu-only, passes fine.

## Manual operations

### Resolving a merge conflict

The issue tells you. Then, locally:

```bash
git fetch origin && git checkout main && git pull
git fetch upstream && git merge upstream/main   # resolve, keeping our features
# resolve conflicts, then:
git add -A && git commit
git push origin main
# rerun: Actions → Custom release → Run workflow (with force)
```

The rerun finds upstream already merged, stamps the next version, and
releases.

### Changing the signing key

1. `go tool mygo keygen -o <dir>` on any machine with the repo.
2. New public key → `updates.publicKey` in `mygo.json`, commit, release.
3. New private key → `gh secret set MYGO_UPDATER_PRIVATE_KEY < mygo-update.key`.
4. Back the private key up off-PC.

Note: apps installed *before* the key change carry the old public key and
will reject updates signed with the new one — they need one manual reinstall
after the first update on the new key. Change keys rarely.

### Adding Linux or macOS builds

Add the platforms to the `-platform` list in the build step (macOS needs the
notarization secrets from upstream's release workflow; Linux needs nothing
extra). The app picks the right manifest per platform by itself.

## Versioning rules

- Upstream `0.6.0` → our first release is `custom-v0.6.1`.
- Upstream ships `0.7.0` → the next sync releases `custom-v0.7.1`.
- Our own fixes between upstream releases bump the patch each time; the
  script takes the higher of the two paths automatically.