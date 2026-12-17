package locallib

import (
	"context"
	"fmt"
	"os"

	"yt-music-player/internal/stream"
)

// resolver folds the local index into a stream.Resolver: a local song ID
// resolves to its file, as a file:// URL the engine decodes itself, and
// everything else passes through to the base.
type resolver struct {
	base stream.Resolver
	idx  *Index
}

// WrapResolver returns base with the local files folded in.
func WrapResolver(base stream.Resolver, idx *Index) stream.Resolver {
	return &resolver{base: base, idx: idx}
}

func (r *resolver) Resolve(ctx context.Context, videoID string) (stream.Stream, error) {
	if !IsSongID(videoID) {
		return r.base.Resolve(ctx, videoID)
	}
	// A restored queue can ask for a local song before the library has
	// been requested through the source, so resolve makes sure the index
	// is scanned rather than assuming the source loaded it first.
	if err := r.idx.Ensure(ctx); err != nil {
		return stream.Stream{}, err
	}
	path, ok := r.idx.Path(videoID)
	if !ok {
		// Never ask the base: a local: ID is no video ID, and passing it
		// on would only answer "invalid video id".
		return stream.Stream{}, fmt.Errorf("locallib: no file for song %q", videoID)
	}
	st, err := os.Stat(path)
	if err != nil {
		return stream.Stream{}, err
	}
	song, _ := r.idx.Song(videoID)
	return stream.Stream{
		URL:      fileURL(path),
		MimeType: "audio/flac",
		Size:     st.Size(),
		Seconds:  float64(song.Seconds),
	}, nil
}

func (r *resolver) Forget(videoID string) {
	if IsSongID(videoID) {
		return
	}
	r.base.Forget(videoID)
}