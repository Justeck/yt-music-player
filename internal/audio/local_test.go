package audio

import (
	"net/url"
	"path/filepath"
	"testing"
)

// TestLocalPathOf pins the file URL to path conversion: a Windows drive
// path (/C:/...) loses its leading slash, every other path stays as it is.
func TestLocalPathOf(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want string
	}{
		{"drive path", "file:///C:/music/a.flac", filepath.FromSlash("C:/music/a.flac")},
		{"plain path", "file:///music/a.flac", filepath.FromSlash("/music/a.flac")},
		{"spaces", "file:///C:/music/my music/a.flac", filepath.FromSlash("C:/music/my music/a.flac")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, err := url.Parse(tt.url)
			if err != nil {
				t.Fatal(err)
			}
			if got := localPathOf(u); got != tt.want {
				t.Errorf("localPathOf(%q) = %q, want %q", tt.url, got, tt.want)
			}
		})
	}
}