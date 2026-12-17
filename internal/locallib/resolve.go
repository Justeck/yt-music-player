package locallib

import (
	"context"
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
	if path, ok := r.idx.Path(videoID); ok {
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
	return r.base.Resolve(ctx, videoID)
}

func (r *resolver) Forget(videoID string) {
	if IsSongID(videoID) {
		return
	}
	r.base.Forget(videoID)
}
