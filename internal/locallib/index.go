package locallib

import (
	"context"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"yt-music-player/internal/catalog"
)

// folder is one scanned folder, as a playlist.
type folder struct {
	playlist catalog.Playlist
	songs    []catalog.Song
}

// order keeps what a Song does not: where its track sits in its album.
type order struct {
	disc, num int
	title     string
}

// Index is the scanned library: songs, albums and folder playlists, in
// memory, with IDs stable across rescans so routes and queues survive.
// It is safe for concurrent use.
type Index struct {
	mu      sync.Mutex
	loaded  bool
	scanErr error

	songs       map[string]catalog.Song
	songIDs     []string
	paths       map[string]string
	orders      map[string]order
	albums      map[string]catalog.Album
	albumIDs    []string
	albumTracks map[string][]string
	folders     map[string]*folder

	gen uint64
}

// NewIndex returns an empty index. Call Ensure to scan.
func NewIndex() *Index {
	return &Index{
		songs:       map[string]catalog.Song{},
		paths:       map[string]string{},
		orders:      map[string]order{},
		albums:      map[string]catalog.Album{},
		albumTracks: map[string][]string{},
		folders:     map[string]*folder{},
	}
}

// Ensure scans once: the first call walks the folders, later ones return
// the first result. A failed scan may be retried by the next call.
func (x *Index) Ensure(ctx context.Context) error {
	x.mu.Lock()
	if x.loaded {
		x.mu.Unlock()
		return x.scanErr
	}
	x.mu.Unlock()
	return x.Refresh(ctx)
}

// Refresh scans the folders again, replacing what the index held.
func (x *Index) Refresh(ctx context.Context) error {
	roots := loadConfig()
	tracks := scan(roots)
	x.mu.Lock()
	defer x.mu.Unlock()
	x.build(tracks, roots)
	x.loaded = true
	x.gen++
	return nil
}

// build indexes tracks, under the lock.
func (x *Index) build(tracks []track, roots []string) {
	x.songs = make(map[string]catalog.Song, len(tracks))
	x.paths = make(map[string]string, len(tracks))
	x.orders = make(map[string]order, len(tracks))
	x.albums = make(map[string]catalog.Album)
	x.albumTracks = map[string][]string{}
	x.folders = map[string]*folder{}

	// Group by album, keeping each album's song IDs.
	type albumGroup struct {
		album catalog.Album
		ids   []string
	}
	albumsByKey := map[string]*albumGroup{}
	// Group by top-level folder, for the folder playlists.
	foldersByPath := map[string]*folder{}

	for _, t := range tracks {
		id := idOf(songPrefix, t.path)
		albumKey := strings.ToLower(t.albumArt + "|" + t.album)
		albumID := idOf(albumPrefix, albumKey)
		x.songs[id] = catalog.Song{
			ID:      id,
			Title:   t.title,
			Artist:  t.artist,
			Album:   t.album,
			AlbumID: albumID,
			Seconds: t.seconds,
			Art:     catalog.Art(t.art),
		}
		x.paths[id] = t.path
		x.orders[id] = order{disc: t.disc, num: t.num, title: t.title}

		g, ok := albumsByKey[albumKey]
		if !ok {
			g = &albumGroup{album: catalog.Album{
				ID:     albumID,
				Title:  t.album,
				Artist: t.albumArt,
				Year:   t.year,
				Kind:   catalog.ReleaseAlbum,
				Art:    catalog.Art(t.art),
			}}
			albumsByKey[albumKey] = g
			x.albums[albumID] = g.album
		}
		g.ids = append(g.ids, id)

		// The folder playlist: the top-level directory under a scanned root.
		if _, top, ok := folderOf(t.path, roots); ok {
			fid := idOf(folderPrefix, top)
			f, ok := foldersByPath[top]
			if !ok {
				f = &folder{playlist: catalog.Playlist{
					ID:    fid,
					Name:  filepath.Base(top),
					Owner: "This PC",
					Art:   catalog.Art(t.art),
				}}
				foldersByPath[top] = f
				x.folders[fid] = f
			}
			f.playlist.Songs = append(f.playlist.Songs, id)
			f.songs = append(f.songs, x.songs[id])
		}
	}

	// Order each album's tracks by disc, then number, then title.
	for _, g := range albumsByKey {
		ids := g.ids
		sort.SliceStable(ids, func(i, j int) bool { return x.less(ids[i], ids[j]) })
		x.albumTracks[g.album.ID] = ids
	}

	x.albumIDs = make([]string, 0, len(x.albums))
	for id := range x.albums {
		x.albumIDs = append(x.albumIDs, id)
	}
	sort.Slice(x.albumIDs, func(i, j int) bool {
		a, b := x.albums[x.albumIDs[i]], x.albums[x.albumIDs[j]]
		if a.Year != b.Year {
			return a.Year < b.Year
		}
		return strings.ToLower(a.Title) < strings.ToLower(b.Title)
	})

	// songIDs: every album's tracks in order, then any stragglers by title.
	x.songIDs = make([]string, 0, len(x.songs))
	for _, id := range x.albumIDs {
		x.songIDs = append(x.songIDs, x.albumTracks[id]...)
	}
	seen := map[string]bool{}
	for _, id := range x.songIDs {
		seen[id] = true
	}
	if len(x.songIDs) < len(x.songs) {
		var rest []string
		for id := range x.songs {
			if !seen[id] {
				rest = append(rest, id)
			}
		}
		sort.Slice(rest, func(i, j int) bool {
			return strings.ToLower(x.songs[rest[i]].Title) < strings.ToLower(x.songs[rest[j]].Title)
		})
		x.songIDs = append(x.songIDs, rest...)
	}

	// The folders by name, their songs by disc and number.
	for _, f := range x.folders {
		sort.SliceStable(f.songs, func(i, j int) bool {
			return x.less(f.songs[i].ID, f.songs[j].ID)
		})
	}
}

// less orders two song IDs by disc, then number, then title.
func (x *Index) less(idA, idB string) bool {
	a, b := x.orders[idA], x.orders[idB]
	if a.disc != b.disc {
		return a.disc < b.disc
	}
	if a.num != b.num {
		return a.num < b.num
	}
	return strings.ToLower(a.title) < strings.ToLower(b.title)
}

// Song returns the local song with the given ID.
func (x *Index) Song(id string) (catalog.Song, bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	s, ok := x.songs[id]
	return s, ok
}

// Path returns the file the local song with the given ID plays.
func (x *Index) Path(id string) (string, bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	p, ok := x.paths[id]
	return p, ok
}

// Album returns the local album with its tracks in order.
func (x *Index) Album(id string) (catalog.Album, []catalog.Song, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	album, ok := x.albums[id]
	if !ok {
		return catalog.Album{}, nil, catalog.ErrNotFound
	}
	ids := x.albumTracks[id]
	tracks := make([]catalog.Song, 0, len(ids))
	for _, sid := range ids {
		tracks = append(tracks, x.songs[sid])
	}
	return album, tracks, nil
}

// Playlist returns the local folder playlist with its songs in order.
func (x *Index) Playlist(id string) (catalog.Playlist, []catalog.Song, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	f, ok := x.folders[id]
	if !ok {
		return catalog.Playlist{}, nil, catalog.ErrNotFound
	}
	return f.playlist, f.songs, nil
}

// Snapshot returns the whole library, as a catalog.Library: the albums
// and songs, and the folder playlists among the Playlists, told from the
// rest by their localfolder: IDs.
func (x *Index) Snapshot() catalog.Library {
	x.mu.Lock()
	defer x.mu.Unlock()
	lib := catalog.Library{
		Playlists: make([]catalog.Playlist, 0, len(x.folders)),
		Albums:    make([]catalog.Album, 0, len(x.albumIDs)),
		Songs:     make([]catalog.Song, 0, len(x.songIDs)),
	}
	for _, id := range x.albumIDs {
		lib.Albums = append(lib.Albums, x.albums[id])
	}
	for _, id := range x.songIDs {
		lib.Songs = append(lib.Songs, x.songs[id])
	}
	folders := make([]*folder, 0, len(x.folders))
	for _, f := range x.folders {
		folders = append(folders, f)
	}
	sort.Slice(folders, func(i, j int) bool {
		return strings.ToLower(folders[i].playlist.Name) < strings.ToLower(folders[j].playlist.Name)
	})
	for _, f := range folders {
		lib.Playlists = append(lib.Playlists, f.playlist)
	}
	return lib
}

// Search matches songs and albums by title, artist or album, case
// insensitive.
func (x *Index) Search(query string) catalog.Results {
	q := strings.ToLower(strings.TrimSpace(query))
	var res catalog.Results
	if q == "" {
		return res
	}
	for _, id := range x.songIDs {
		s := x.songs[id]
		if strings.Contains(strings.ToLower(s.Title), q) ||
			strings.Contains(strings.ToLower(s.Artist), q) ||
			strings.Contains(strings.ToLower(s.Album), q) {
			res.Songs = append(res.Songs, s)
		}
	}
	for _, id := range x.albumIDs {
		a := x.albums[id]
		if strings.Contains(strings.ToLower(a.Title), q) ||
			strings.Contains(strings.ToLower(a.Artist), q) {
			res.Albums = append(res.Albums, a)
		}
	}
	return res
}

// Gen changes whenever a scan replaces the library, so callers can cache
// what they derive from it.
func (x *Index) Gen() uint64 {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.gen
}

// folderOf returns the top-level directory under a scanned root that holds
// path, with the root itself.
func folderOf(path string, roots []string) (root, top string, ok bool) {
	for _, r := range roots {
		r = filepath.Clean(r)
		rel, err := filepath.Rel(r, path)
		if err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		dir, _ := filepath.Split(rel)
		if dir == "" {
			return r, r, true
		}
		return r, filepath.Join(r, filepath.Clean(dir)), true
	}
	return "", "", false
}
