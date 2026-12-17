package audio

import (
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"

	mygoaudio "github.com/egoist/mygo/audio"

	// FLAC decodes a file:// stream at its full resolution.
	_ "github.com/egoist/mygo/audio/flac"
)

// localStream plays a file on disk, decoded as it plays: no network, no
// transcode, the file's own rate and depth. It stands in for an opusStream:
// decoded counts the frames Read handed out, atEnd that it reached the end.
type localStream struct {
	mygoaudio.Decoder
	f *os.File

	decoded atomic.Int64
	atEnd   atomic.Bool
}

// newLocalStream opens path and decodes it, sniffing its format.
func newLocalStream(path string) (*localStream, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	d, _, err := mygoaudio.NewDecoder(f)
	if err != nil {
		f.Close()
		return nil, err
	}
	return &localStream{Decoder: d, f: f}, nil
}

// Read decodes the next frames, counting them for the stall logic.
func (s *localStream) Read(buf []float32) (int, error) {
	n, err := s.Decoder.Read(buf)
	if ch := s.Channels(); ch > 0 {
		s.decoded.Add(int64(n) / int64(ch))
	}
	if err != nil {
		s.atEnd.Store(true)
	}
	return n, err
}

// Close closes the file; the output closes the decoder too, and a file
// closed twice only errs the second time.
func (s *localStream) Close() error { return s.f.Close() }

// localPathOf is the file a file:// URL names: file:///C:/music/a.flac is
// C:\music\a.flac on Windows, /music/a.flac elsewhere.
func localPathOf(u *url.URL) string {
	p := u.Path
	// A Windows path arrives as /C:/music/a.flac: drop the slash before
	// the drive letter, else FromSlash turns it into \C:\music\a.flac.
	if len(p) > 2 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.FromSlash(p)
}
