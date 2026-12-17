package locallib

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yt-music-player/internal/stream"
)

// baseSpy is a stream.Resolver that records what it was asked for, and
// always fails: the base serves YouTube, so anything it hears with a
// local: ID is the bug.
type baseSpy struct{ asked []string }

func (b *baseSpy) Resolve(ctx context.Context, videoID string) (stream.Stream, error) {
	b.asked = append(b.asked, videoID)
	return stream.Stream{}, stream.ErrUnplayable
}

func (b *baseSpy) Forget(videoID string) {}

// fakeIndex returns an index holding one song on a real (tiny) file,
// already scanned, so tests need no FLAC parsing.
func fakeIndex(t *testing.T) (*Index, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "song.flac")
	if err := os.WriteFile(path, []byte("flac"), 0o644); err != nil {
		t.Fatal(err)
	}
	idx := NewIndex()
	idx.build([]track{{path: path, title: "Song", seconds: 42}}, []string{dir})
	idx.mu.Lock()
	idx.loaded = true
	idx.mu.Unlock()
	return idx, path
}

// A local song resolves to its file URL, without the base being asked.
func TestResolverServesLocalSongs(t *testing.T) {
	idx, path := fakeIndex(t)
	base := &baseSpy{}
	r := WrapResolver(base, idx)

	st, err := r.Resolve(context.Background(), idx.songIDs[0])
	if err != nil {
		t.Fatal(err)
	}
	if got, want := st.URL, fileURL(path); got != want {
		t.Errorf("URL = %q, want %q", got, want)
	}
	if st.MimeType != "audio/flac" {
		t.Errorf("MimeType = %q", st.MimeType)
	}
	if st.Seconds != 42 {
		t.Errorf("Seconds = %v, want 42", st.Seconds)
	}
	if len(base.asked) != 0 {
		t.Errorf("base asked for %v, want nothing", base.asked)
	}
}

// A local ID on a cold index scans the index instead of leaking the ID
// to the base, which would answer "invalid video id" and skip the song.
// This is the regression: a restored queue asked to play before the
// library page had ever loaded the index.
func TestResolverDoesNotLeakLocalIDsToBase(t *testing.T) {
	// Point the config at an empty folder, so Ensure scans nothing real.
	cfg := t.TempDir()
	music := t.TempDir()
	t.Setenv("AppData", cfg)
	t.Setenv("XDG_CONFIG_HOME", cfg)
	cfgDir := filepath.Join(cfg, "yt-music-player")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "local.json"),
		[]byte(`{"folders": [`+quote(music)+`]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	base := &baseSpy{}
	r := WrapResolver(base, NewIndex())
	_, err := r.Resolve(context.Background(), "local:deadbeefdeadbeef")
	if err == nil {
		t.Fatal("want an error for a song with no file")
	}
	if len(base.asked) != 0 {
		t.Errorf("base asked for %v: a local ID leaked to the base resolver", base.asked)
	}
	if !strings.Contains(err.Error(), "locallib") {
		t.Errorf("error = %v, want it to name locallib", err)
	}
}

// Everything else still passes through to the base.
func TestResolverPassesThrough(t *testing.T) {
	idx, _ := fakeIndex(t)
	base := &baseSpy{}
	r := WrapResolver(base, idx)

	if _, err := r.Resolve(context.Background(), "dQw4w9WgXcQ"); err == nil {
		t.Fatal("want the base's error")
	}
	if len(base.asked) != 1 || base.asked[0] != "dQw4w9WgXcQ" {
		t.Errorf("base asked for %v", base.asked)
	}
}

func quote(s string) string { return `"` + strings.ReplaceAll(s, `\`, `\\`) + `"` }