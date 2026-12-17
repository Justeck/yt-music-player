package main

import (
	"strings"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/fetchstate"
	"yt-music-player/internal/loader"
	"yt-music-player/locales"

	"github.com/egoist/mygo/ui"
)

// localPage shows the PC's own music: folders and albums scanned from the
// audio files under the folders set in local.json. Opening one routes to
// the album and playlist pages like any other collection.
func (a *app) localPage(c *ui.Context, w float32) {
	switch f := a.feedState(loader.LocalRes); {
	case f.State == fetchstate.Failed:
		loadFailed(c, locales.LocalFailed(), f.Err, func() { a.loader.Retry(loader.LocalRes) })
	case f.State == fetchstate.Loading:
		a.localSkeleton(c, w)
	default:
		a.localContent(c, w)
	}
}

func (a *app) localContent(c *ui.Context, w float32) {
	folders := a.localFolders()
	albums := a.loader.Local().Albums
	if len(folders) == 0 && len(albums) == 0 {
		pageList(c, &a.page.local, th.Space(1), 0, nil, func() {
			a.localHeader(c, nil)
			message(c, icLocal, locales.LocalEmptyTitle(), locales.LocalEmptyDetail(), 2, nil)
		}, nil)
		return
	}
	cards := a.localAlbumCards()
	cols := libraryColumns(w)
	pageList(c, &a.page.local, th.Space(1), (len(albums)+cols-1)/cols, nil,
		func() { a.localHeader(c, folders) },
		func(row int) {
			grid := ui.Grid(c).Columns(cols).GapX(libraryGap()).Padding(0, rowBleed)
			if row > 0 {
				grid.MarginTop(th.Space(7))
			}
			grid.Children(func() {
				for i := row * cols; i < min(len(albums), (row+1)*cols); i++ {
					al := &albums[i]
					if mediaCard(c, cards[i].key, al.Art, al.Title, cards[i].sub, 0, false).Clicked() {
						a.router.Push(albumPath(al.ID))
					}
				}
			})
		})
}

// localHeader is the page's title, then the folders and albums sections.
func (a *app) localHeader(c *ui.Context, folders []catalog.Playlist) {
	ui.Column(c).Padding(0, rowBleed).Gap(th.Space(6)).Children(func() {
		ui.Row(c).Gap(th.Space(4)).AlignItems(ui.Center).Children(func() {
			heading(c, locales.NavLocal(), th.Type.Page, 1).Grow(1)
			if iconButton(c, "local-refresh", icRefresh, locales.Retry(), btnAction, iconOpts{}).Clicked() {
				a.loader.Retry(loader.LocalRes)
			}
		})
		if len(folders) > 0 {
			sectionHeader(c, "local-folders", "", locales.LocalFolders(), "")
			ui.Row(c).Wrap().Gap(th.Space(5)).Padding(0, 0, th.Space(1), 0).Children(func() {
				for i := range folders {
					pl := &folders[i]
					if mediaCard(c, pl.ID, pl.Art, pl.Name, playlistLine(*pl, true), 0, false).Clicked() {
						a.router.Push(playlistPath(pl.ID))
					}
				}
			})
		}
		if len(a.loader.Local().Albums) > 0 {
			sectionHeader(c, "local-albums", "", locales.Albums(), "")
		}
	})
}

func (a *app) localSkeleton(c *ui.Context, w float32) {
	size := th.Layout.Sized()
	loadingStatus(c).MarginBottom(-th.Space(6))
	bone(c, 160, 11, 5)
	bone(c, 240, 22, 8)
	ui.Column(c).Gap(th.Space(4)).Children(func() {
		bone(c, 120, 11, 5)
		cols := libraryColumns(w)
		ui.Grid(c).Columns(cols).GapX(libraryGap()).GapY(th.Space(0.5)).Children(func() {
			for range cols * 3 {
				boneCard(c, size.Cell, size.Cell, 0.5)
			}
		})
	})
}

// localFolders are the library's folder playlists, which carry the
// localfolder: prefix; the rest of Library.Playlists are the saved ones.
func (a *app) localFolders() []catalog.Playlist {
	m := &a.memo.localFolders
	if m.stale(a.cat.Gen()) {
		all := a.loader.Local().Playlists
		m.v = make([]catalog.Playlist, 0, len(all))
		for _, pl := range all {
			if strings.HasPrefix(pl.ID, "localfolder:") {
				m.v = append(m.v, pl)
			}
		}
	}
	return m.v
}

// localAlbumCards is the albums' sub line, boxed once per catalog Gen.
func (a *app) localAlbumCards() []cardText {
	albums := a.loader.Local().Albums
	m := &a.memo.localAlbums
	if m.stale(a.cat.Gen()) {
		m.v = make([]cardText, len(albums))
		for i, al := range albums {
			m.v[i] = cardText{key: al.ID, sub: albumByline(al)}
		}
	}
	return m.v
}
