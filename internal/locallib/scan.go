package locallib

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/mewkiz/flac"
	"github.com/mewkiz/flac/meta"
)

// track is one FLAC file, as read from its tags and stream info.
type track struct {
	path     string
	title    string
	artist   string
	albumArt string // ALBUMARTIST, else ARTIST
	album    string
	disc     int
	num      int
	year     int
	seconds  int
	art      string // file:// URL of the front cover, or empty
}

// scan walks the folders for FLAC files and parses them, NumCPU at a time.
// A file that will not parse is skipped: one bad file never fails a scan.
func scan(folders []string) []track {
	var paths []string
	seen := map[string]bool{}
	for _, folder := range folders {
		folder = filepath.Clean(folder)
		filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				// A folder that cannot be read is skipped, not fatal.
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() || !isFLAC(path) {
				return nil
			}
			if abs, err := filepath.Abs(path); err == nil {
				path = abs
			}
			if seen[path] {
				return nil
			}
			seen[path] = true
			paths = append(paths, path)
			return nil
		})
	}

	workers := runtime.NumCPU()
	if workers > len(paths) {
		workers = len(paths)
	}
	jobs := make(chan string)
	mu := sync.Mutex{}
	var tracks []track
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var mine []track
			for path := range jobs {
				if t, ok := parseFLAC(path); ok {
					mine = append(mine, t)
				}
			}
			mu.Lock()
			tracks = append(tracks, mine...)
			mu.Unlock()
		}()
	}
	for _, path := range paths {
		jobs <- path
	}
	close(jobs)
	wg.Wait()
	return tracks
}

// isFLAC reports whether path names a FLAC file, by extension.
func isFLAC(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".flac")
}

// parseFLAC reads one file's tags, length and front cover. The cover is
// written to the art cache when it is not there yet.
func parseFLAC(path string) (track, bool) {
	st, err := flac.ParseFile(path)
	if err != nil {
		return track{}, false
	}
	defer st.Close()

	t := track{path: path}
	if st.Info != nil && st.Info.SampleRate > 0 {
		t.seconds = int(st.Info.NSamples / uint64(st.Info.SampleRate))
	}
	var cover *meta.Picture
	for _, block := range st.Blocks {
		switch body := block.Body.(type) {
		case *meta.VorbisComment:
			for _, tag := range body.Tags {
				setTag(&t, tag[0], tag[1])
			}
		case *meta.Picture:
			if body.Type == 3 && cover == nil && body.MIME != "-->" && len(body.Data) > 0 {
				cover = body
			}
		}
	}
	if t.title == "" {
		t.title = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	if t.artist == "" {
		t.artist = "Unknown Artist"
	}
	if t.albumArt == "" {
		t.albumArt = t.artist
	}
	if t.album == "" {
		t.album = "Unknown Album"
	}
	if cover != nil {
		t.art = cacheArt(cover)
	}
	return t, true
}

// setTag applies one Vorbis comment tag to t.
func setTag(t *track, name, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	switch strings.ToUpper(name) {
	case "TITLE":
		t.title = value
	case "ARTIST":
		t.artist = value
	case "ALBUMARTIST":
		t.albumArt = value
	case "ALBUM":
		t.album = value
	case "TRACKNUMBER":
		t.num = leadingInt(value)
	case "DISCNUMBER", "DISC":
		t.disc = leadingInt(value)
	case "DATE", "YEAR":
		t.year = leadingInt(value)
	}
}

// leadingInt reads the digits at the front of s: "3/12" is 3, "2024-01-05"
// is 2024.
func leadingInt(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			break
		}
		n = n*10 + int(s[i]-'0')
	}
	return n
}

// cacheArt writes a picture to the art cache, named by the hash of its
// bytes, and returns its file:// URL.
func cacheArt(pic *meta.Picture) string {
	sum := sha256.Sum256(pic.Data)
	name := hex.EncodeToString(sum[:8]) + extOfMIME(pic.MIME)
	artDir := artDir()
	if _, err := os.Stat(filepath.Join(artDir, name)); err != nil {
		os.MkdirAll(artDir, 0o755)
		os.WriteFile(filepath.Join(artDir, name), pic.Data, 0o644)
	}
	return fileURL(filepath.Join(artDir, name))
}

// extOfMIME maps a picture's MIME type to a file extension.
func extOfMIME(mime string) string {
	switch strings.ToLower(mime) {
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "image/bmp":
		return ".bmp"
	default:
		return ".jpg"
	}
}

// fileURL makes a file:// URL of a path, for artwork the UI fetches.
func fileURL(path string) string {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p // C:/... becomes /C:/...; the engine strips it back
	}
	return "file://" + p
}
