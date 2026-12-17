package locallib

import (
	"context"
	"errors"

	"yt-music-player/internal/catalog"
)

// source folds the local index into a catalog.Source: local album and
// playlist IDs are answered from the index, and everything else passes
// through to the base. Search answers from both, local first.
type source struct {
	base     catalog.Source
	accounts catalog.Accounts
	idx      *Index
}

// Wrap returns base with the local library folded in. A base that is also
// catalog.Accounts keeps signing in and out through it.
func Wrap(base catalog.Source, idx *Index) catalog.Source {
	s := &source{base: base, idx: idx}
	if a, ok := base.(catalog.Accounts); ok {
		s.accounts = a
	}
	return s
}

func (s *source) Search(ctx context.Context, query string) (catalog.Results, error) {
	if err := s.idx.Ensure(ctx); err != nil {
		return catalog.Results{}, err
	}
	local := s.idx.Search(query)
	res, err := s.base.Search(ctx, query)
	if err != nil {
		// Local results still answer a search the base could not serve.
		if errors.Is(err, catalog.ErrNotFound) || local.IsEmpty() {
			return res, err
		}
		return local, nil
	}
	if local.IsEmpty() {
		return res, nil
	}
	res.Songs = append(local.Songs, res.Songs...)
	res.Albums = append(local.Albums, res.Albums...)
	return res, nil
}

func (s *source) Album(ctx context.Context, id string) (catalog.Album, []catalog.Song, error) {
	if IsAlbumID(id) {
		if err := s.idx.Ensure(ctx); err != nil {
			return catalog.Album{}, nil, err
		}
		return s.idx.Album(id)
	}
	return s.base.Album(ctx, id)
}

func (s *source) Playlist(ctx context.Context, id string) (catalog.Playlist, []catalog.Song, error) {
	if IsPlaylistID(id) {
		if err := s.idx.Ensure(ctx); err != nil {
			return catalog.Playlist{}, nil, err
		}
		return s.idx.Playlist(id)
	}
	return s.base.Playlist(ctx, id)
}

func (s *source) Home(ctx context.Context) (catalog.Home, error) {
	return s.base.Home(ctx)
}

func (s *source) Explore(ctx context.Context) (catalog.Explore, error) {
	return s.base.Explore(ctx)
}

func (s *source) Lyrics(ctx context.Context, songID string) (catalog.Lyrics, error) {
	return s.base.Lyrics(ctx, songID)
}

func (s *source) Account(ctx context.Context) (catalog.Account, error) {
	return s.base.Account(ctx)
}

// Library returns the base's library, the local folders added before it.
func (s *source) Library(ctx context.Context) (catalog.Library, error) {
	lib, err := s.base.Library(ctx)
	if err != nil && !errors.Is(err, catalog.ErrSignedOut) {
		return lib, err
	}
	if err := s.idx.Ensure(ctx); err != nil {
		return lib, err
	}
	local := s.idx.Snapshot()
	lib.Playlists = append(local.Playlists, lib.Playlists...)
	lib.Albums = append(local.Albums, lib.Albums...)
	lib.Songs = append(local.Songs, lib.Songs...)
	return lib, nil
}

func (s *source) Like(ctx context.Context, songID string, liked bool) error {
	return s.base.Like(ctx, songID, liked)
}

// Local returns the local library: the scanned albums, songs and folder
// playlists, and nothing else. The daemon's ask serves it for the front-end's
// local page.
func (s *source) Local(ctx context.Context) (catalog.Library, error) {
	if err := s.idx.Ensure(ctx); err != nil {
		return catalog.Library{}, err
	}
	return s.idx.Snapshot(), nil
}

// SignIn signs the base in.
func (s *source) SignIn(ctx context.Context, credentials string) (catalog.Account, error) {
	if s.accounts == nil {
		return catalog.Account{}, errors.New("locallib: base has no accounts")
	}
	return s.accounts.SignIn(ctx, credentials)
}

// SignOut signs the base out.
func (s *source) SignOut() error {
	if s.accounts == nil {
		return errors.New("locallib: base has no accounts")
	}
	return s.accounts.SignOut()
}
