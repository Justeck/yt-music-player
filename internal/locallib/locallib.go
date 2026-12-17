// Package locallib plays music from folders on disk, at full resolution:
// FLAC files decoded straight from the file, no download, no transcode.
//
// It scans the folders of local.json for FLAC files, reads their tags and
// front covers, and indexes them into a catalog-shaped library with IDs of
// its own (local:, localalbum:, localfolder:). Wrap folds the index into a
// catalog.Source next to the streaming one, and WrapResolver folds the file
// paths into a stream.Resolver, so the daemon serves local music exactly
// like the rest: same queue, same engine, same UI.
//
// Only ytmd links this package: the front-end sees the same IDs and calls
// the same methods, and knows nothing of folders.
package locallib

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ID prefixes, so every layer tells local music from the rest by its ID
// alone.
const (
	songPrefix   = "local:"
	albumPrefix  = "localalbum:"
	folderPrefix = "localfolder:"
)

// IsSongID reports whether id names a local song.
func IsSongID(id string) bool { return strings.HasPrefix(id, songPrefix) }

// IsAlbumID reports whether id names a local album.
func IsAlbumID(id string) bool { return strings.HasPrefix(id, albumPrefix) }

// IsPlaylistID reports whether id names a local folder playlist.
func IsPlaylistID(id string) bool { return strings.HasPrefix(id, folderPrefix) }

// idOf hashes s to a short hex ID, prefixed.
func idOf(prefix, s string) string {
	sum := sha256.Sum256([]byte(s))
	return prefix + hex.EncodeToString(sum[:8])
}

// dir is the player's config directory: where local.json and the local
// artwork cache live, beside daemon.json.
func dir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, "yt-music-player")
}

// configPath is the file naming the folders to scan.
func configPath() string { return filepath.Join(dir(), "local.json") }

// artDir caches the extracted front covers, named by the hash of their
// bytes, so a rescan never rewrites what is already there.
func artDir() string { return filepath.Join(dir(), "local-art") }

// config is what local.json holds.
type config struct {
	Folders []string `json:"folders"`
}

// loadConfig reads local.json. When it is absent, the user's Music folder
// is the first seed, written back so the next launch scans the same places.
func loadConfig() []string {
	path := configPath()
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		home, _ := os.UserHomeDir()
		seed := config{Folders: []string{filepath.Join(home, "Music")}}
		if fb, err := json.MarshalIndent(seed, "", "  "); err == nil {
			os.MkdirAll(filepath.Dir(path), 0o755)
			os.WriteFile(path, append(fb, '\n'), 0o644)
		}
		return seed.Folders
	}
	if err != nil {
		return nil
	}
	var c config
	if json.Unmarshal(b, &c) != nil {
		return nil
	}
	return c.Folders
}
