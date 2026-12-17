package main

import (
	"bytes"
	"context"
	"slices"
	"testing"
	"time"
	"yt-music-player/internal/api"
	"yt-music-player/internal/budget"
	"yt-music-player/internal/catalog"
)

// frameBudget is what a steady frame of a page may cost; builds is 1 for a
// page that does not animate. liveKB bounds the heap the screen retains:
// the Tester and the app, with the catalog and decoded thumbnails.
type frameBudget struct {
	allocs, bytes, builds float64
	liveKB                int64
}

// frameBudgets are BenchmarkPages' ceilings, live KB some 15% over today's.
// The now-playing panel's Up next is a ui.List of the whole queue, and a
// list's shown rows cost about an alloc a frame each, MyGo's own: its
// layout re-measures the rows it shows every frame, whatever they hold.
// The Queue page's rows pay the same, so the pages that show the panel
// carry the rows it lists over theirs.
var frameBudgets = map[string]frameBudget{
	"Home":              {41, 1440, 1, 4460}, // 38 allocs, 1392 B, 3921 KB today.
	"Explore":           {24, 880, 1, 3910},  // 21 allocs, 848 B, 3422 KB today.
	"Library/Playlists": {38, 1740, 1, 3040}, // 35 allocs, 1680 B, 2890 KB today.
	"Library/Songs":     {43, 2240, 1, 4020}, // 40 allocs, 2168 B, 3831 KB today.
	"Library/Albums":    {40, 2100, 1, 3090}, // 37 allocs, 2032 B, 2943 KB today.
	"Library/Artists":   {40, 2090, 1, 3080}, // 37 allocs, 2016 B, 2935 KB today.
	"Album":             {33, 1450, 1, 2750}, // 30 allocs, 1400 B, 2616 KB today.
	"Playlist":          {33, 1450, 1, 3330}, // 30 allocs, 1400 B, 3166 KB today.
	"LikedMusic":        {32, 1380, 1, 3150}, // 29 allocs, 1336 B, 3003 KB today.
	"Search":            {28, 1460, 1, 2630}, // 25 allocs, 1408 B, 2506 KB today.
	"Home/PanelHidden":  {25, 980, 1, 4280},  // 21 allocs, 848 B, 3719 KB today.
	"Home/Lyrics":       {30, 1160, 1, 4420}, // 26 allocs, 1008 B, 3838 KB today.
	// The equalizer only paints: the frame builds once.
	"Home/Playing":       {42, 1570, 1, 4460}, // 39 allocs, 1520 B, 3923 KB today.
	"Library/Songs/2000": {43, 2240, 1, 5220}, // 40 allocs, 2168 B (as 18 songs), 4943 KB today.
	// The covers' pixels at the size they show.
	"Library/Albums/Thumbnails": {40, 2100, 1, 9020}, // 37 allocs, 2032 B, 8191 KB today.
	// Some 90 covers of 352 px.
	"Home/Feed": {41, 1440, 1, 55300}, // 38 allocs, 1392 B, 48110 KB today.
	// The page's covers and those of Home artwork's memory keeps, not
	// all those MyGo's states of Home keep (releaseBitmap).
	"Library/Playlists/AfterFeed": {38, 1740, 1, 51600}, // 35 allocs, 1680 B, 44565 KB today.
	"Playlist/2000":               {33, 1450, 1, 5470},  // 30 allocs, 1400 B, 5121 KB today.
	// The sheet's radios and segmented controls, MyGo's, built only while
	// it is open; a disabled switch's Opacity paints a layer (MyGo 0.8).
	"Home/Appearance": {79, 2710, 1, 5510}, // 76 allocs, 2624 B, 4834 KB today, with the background player's switches.
	"LikedMusic/2000": {32, 1380, 1, 5960}, // 29 allocs, 1336 B, 5573 KB today.
	// ListState.Reorder makes each row built a drag source: 14 allocs,
	// MyGo's (list.go's dragFrom), by the rows shown, not the queue's.
	"Queue":      {46, 1610, 1, 4010}, // 43 allocs, 1552 B, 3819 KB today.
	"Queue/2000": {46, 1610, 1, 5700}, // 43 allocs, 1552 B (as 18 songs), 5430 KB today.
	// Home builds hidden behind it, keeping its state: Home's allocations.
	"Cover":        {50, 1590, 1, 4880}, // 47 allocs, 1536 B, 4239 KB today in a full-package run on Windows (3777 KB on macOS); the queue panel's rows cost more on Windows' font metrics.
	"Cover/Lyrics": {30, 1160, 1, 3640}, // 26 allocs, 1008 B, 3161 KB today.
	// Home/PanelHidden's: Home behind it, no panel.
	"LyricsView": {25, 980, 1, 3460}, // 21 allocs, 848 B, 3002 KB today.
}

// frameRuns is how many steady frames a budget averages; they cost the same.
const frameRuns = 10

func TestBudgetFrames(t *testing.T) {
	if budget.Race {
		t.Skip("the race detector allocates on its own")
	}
	for _, pc := range pageCases {
		t.Run(pc.name, func(t *testing.T) {
			want, ok := frameBudgets[pc.name]
			if !ok {
				t.Fatal("no budget: add the page to frameBudgets")
			}
			s := showPage(t, pc.name, pc.setup)
			s.steady()
			s.builds = 0
			got := budget.Measure(frameRuns, s.tt.Frame)
			builds := float64(s.builds) / (frameRuns + 1)
			live := retainedKB(t, &s)
			t.Logf("a frame: %.0f allocs, %.0f B, %.2f builds; %d KB live", got.Allocs, got.Bytes, builds, live)
			overBudget(t, "allocs a frame", got.Allocs, want.allocs)
			overBudget(t, "bytes a frame", got.Bytes, want.bytes)
			overBudget(t, "builds a frame", builds, want.builds)
			overBudget(t, "KB live", float64(live), float64(want.liveKB))
		})
	}
}

func overBudget(t *testing.T, what string, got, ceiling float64) {
	t.Helper()
	if got > ceiling {
		t.Errorf("%.2f %s, budget %.2f", got, what, ceiling)
	}
}

// interactionBudget is what an op may cost, input plus settled frames,
// averaged over runs ops after a first one; with perBuild, allocs and bytes
// are per build instead.
type interactionBudget struct {
	allocs, bytes, builds float64
	runs                  int
	perBuild              bool
}

// interactionBudgets are BenchmarkInteractions' ceilings; builds are exact:
// the Tester's clock stands still, so a hover settles its 20 frames, each
// built, at the input's instant. The hero's slow posed thumbnails are held
// per build; hovers, up to 400 ms an op, take fewer runs. The Up next
// panel's ui.List adds ~11 allocs to every build a hover settles, so the
// hover budgets carry the panel's rows as frameBudgets do.
var interactionBudgets = map[string]interactionBudget{
	// The row's fade only paints; its Add to queue button, built while
	// hovered, makes MyGo's ~3.9 KB record of its color's fade.
	"HoverRows":  {46, 9930, 1, 20, false},   // 43 allocs, 8998 B today.
	"HoverCards": {790, 29200, 20, 3, false}, // 760 allocs, 27840 B today.
	"HoverPlay":  {792, 36400, 20, 3, false}, // 762 allocs, 34752 B today, Add to queue's fade as HoverRows'.
	"HoverHero":  {41, 1460, 20, 3, true},    // 38 allocs, 1392 B a build today.
	// The placeholder's painted sleeves.
	"HoverHero/Painted": {790, 29200, 20, 3, false}, // 760 allocs, 27840 B today.
	// Rows coming into view, their text laid out anew, then the row the
	// scroll brought under the pointer built hovered.
	"ScrollSongs": {530, 32800, 2, 10, false}, // 510 allocs, 31355 B today.
	// 3 builds deleting a letter, 2 typing one: 53 over 21 ops.
	"TypeSearch":  {152, 9050, 2.53, 20, false}, // 146 allocs, 8666 B today.
	"LibraryTabs": {130, 52500, 1, 8, false},    // 125 allocs, 46116 B today.
	// With the other front-end's request and ytmd's work, in this process.
	"remote-event": {83, 3880, 1, 20, false}, // 80 allocs, 3785 B today.
	// The event's 2000 IDs decode, as on any page (remote's Mirror); the
	// page derives only its title's line.
	"QueueEvent":     {2380, 172760, 1, 20, false}, // 2081 allocs, 150575 B today.
	"HoverQueueRows": {48, 8370, 1, 20, false},     // 45 allocs, 7622 B today.
}

func TestBudgetInteractions(t *testing.T) {
	if budget.Race {
		t.Skip("the race detector allocates on its own")
	}
	for _, ic := range interactionCases {
		t.Run(ic.name, func(t *testing.T) {
			want, ok := interactionBudgets[ic.name]
			if !ok {
				t.Fatal("no budget: add the interaction to interactionBudgets")
			}
			s, op := interacting(t, ic.setup, ic.start)
			s.builds = 0
			i := 0
			got := budget.Measure(want.runs, func() {
				op(i)
				i++
			})
			builds := float64(s.builds) / float64(want.runs+1)
			per := "an op"
			if want.perBuild {
				per = "a build"
				got.Allocs, got.Bytes = got.Allocs/builds, got.Bytes/builds
			}
			t.Logf("%s: %.1f allocs, %.0f B; %.2f builds an op", per, got.Allocs, got.Bytes, builds)
			overBudget(t, "allocs "+per, got.Allocs, want.allocs)
			overBudget(t, "bytes "+per, got.Bytes, want.bytes)
			overBudget(t, "builds an op", builds, want.builds)
		})
	}
}

// thumbSource is the placeholder with thumbnailServer art, as YouTube
// Music's, except the playing song (kept): its cover tints the window,
// which would ease to each color as thumbnails load, 20 Tester frames each.
type thumbSource struct {
	*catalog.PlaceholderSource
	kept string
}

func (s thumbSource) song(song *catalog.Song) {
	if song.ID != s.kept {
		song.Art = thumbArt(song.Art)
	}
}

func (s thumbSource) songs(songs []catalog.Song) []catalog.Song {
	for i := range songs {
		s.song(&songs[i])
	}
	return songs
}

func thumbAlbums(albums []catalog.Album) []catalog.Album {
	for i := range albums {
		albums[i].Art = thumbArt(albums[i].Art)
	}
	return albums
}

func (s thumbSource) Search(ctx context.Context, q string) (catalog.Results, error) {
	r, err := s.PlaceholderSource.Search(ctx, q)
	r.Songs, r.Albums = s.songs(r.Songs), thumbAlbums(r.Albums)
	return r, err
}

func (s thumbSource) Home(ctx context.Context) (catalog.Home, error) {
	h, err := s.PlaceholderSource.Home(ctx)
	for _, sh := range h.Shelves {
		for i := range sh.Items {
			it := &sh.Items[i]
			s.song(&it.Song)
			it.Album.Art = thumbArt(it.Album.Art)
			it.Playlist.Art = thumbArt(it.Playlist.Art)
			it.Artist.Art = thumbArt(it.Artist.Art)
		}
	}
	return h, err
}

func (s thumbSource) Explore(ctx context.Context) (catalog.Explore, error) {
	e, err := s.PlaceholderSource.Explore(ctx)
	e.NewReleases, e.Trending = thumbAlbums(e.NewReleases), s.songs(e.Trending)
	return e, err
}

func (s thumbSource) Library(ctx context.Context) (catalog.Library, error) {
	l, err := s.PlaceholderSource.Library(ctx)
	l.Songs, l.Albums = s.songs(l.Songs), thumbAlbums(l.Albums)
	for i := range l.Playlists {
		l.Playlists[i].Art = thumbArt(l.Playlists[i].Art)
	}
	for i := range l.Artists {
		l.Artists[i].Art = thumbArt(l.Artists[i].Art)
	}
	return l, err
}

// thumbScreen shows loc over thumbSource once its thumbnails loaded.
func thumbScreen(loc string) func(testing.TB) *screen {
	return func(tb testing.TB) *screen {
		// The song ytmd's queue starts at.
		playing := catalog.Placeholder().Songs[0].ID
		a, q := sourceApp(tb, thumbSource{catalog.NewPlaceholderSource(0), playing})
		a.loader.Debounce = 0
		a.router.Push(loc)
		return showApp(tb, a, q)
	}
}

func playingScreen(playing, focused bool) func(testing.TB) *screen {
	return func(tb testing.TB) *screen {
		a, q, e := playbackApp(tb, &instantResolver{})
		startPlaying(tb, a, q, e)
		a.client.Seek(60)
		a.progress.setFocused(focused)
		if !playing {
			a.client.Pause()
		}
		syncDaemon(tb, q)
		return showApp(tb, a, q)
	}
}

// onLyricsTab shows show's panel at the Lyrics tab, loaded.
func onLyricsTab(show func(testing.TB) *screen) func(testing.TB) *screen {
	return func(tb testing.TB) *screen {
		s := show(tb)
		s.a.panel.tab = tabLyrics
		settleLoads(tb, s.tt, s.a, s.q)
		return s
	}
}

// inFull shows show's song in view.
func inFull(view fullView, show func(testing.TB) *screen) func(testing.TB) *screen {
	return func(tb testing.TB) *screen {
		s := show(tb)
		s.a.enterFull(view, false)
		settleLoads(tb, s.tt, s.a, s.q)
		return s
	}
}

// Idle screens must ask for no frame for longer than any step on them: the
// position's 1 s step while playing, else a few display frames.
const (
	playingQuiet = time.Second + 100*time.Millisecond
	pageQuiet    = 250 * time.Millisecond
)

// idleCases must draw no frame for quiet once settled: an idle window
// draws nothing and frees GPU memory. Playing focused is the control (the
// equalizer moves).
var idleCases = []struct {
	name   string
	screen func(testing.TB) *screen
	quiet  time.Duration
	moves  bool
}{
	{"Paused", playingScreen(false, true), playingQuiet, false},
	{"Lyrics/Paused", onLyricsTab(playingScreen(false, true)), playingQuiet, false},
	{"Cover/Paused", inFull(fullCover, playingScreen(false, true)), playingQuiet, false},
	{"Cover/Lyrics/Paused", inFull(fullCover, onLyricsTab(playingScreen(false, true))), playingQuiet, false},
	{"Cover/Playing/focused", inFull(fullCover, playingScreen(true, true)), playingQuiet, true},
	{"Playing/focused", playingScreen(true, true), playingQuiet, true},
	{"Home", thumbScreen(pathHome), pageQuiet, false},
	{"Explore", thumbScreen(pathExplore), pageQuiet, false},
	{"Library", thumbScreen(libraryPath(tabAlbums)), pageQuiet, false},
	{"Search", thumbScreen(searchPath("lumen")), pageQuiet, false},
	// It follows the current song, reading which rows show.
	{"Queue", thumbScreen(pathQueue), pageQuiet, false},
	// The next frame is due as the position shown turns 65 s.
	{"Playing/unfocused", playingScreen(true, false), playingQuiet, false},
	{"Cover/Playing/unfocused", inFull(fullCover, playingScreen(true, false)), playingQuiet, false},
	// Nothing shows the position: only the next line's start, at 62 s.
	{"LyricsView/Playing/focused", inFull(fullLyrics, playingScreen(true, true)), playingQuiet, false},
	{"LyricsView/Paused", inFull(fullLyrics, playingScreen(false, true)), playingQuiet, false},
	{"LyricsView/Untimed/Playing", inFull(fullLyrics, untimedPlayingScreen), playingQuiet, false},
}

func TestBudgetIdleFrames(t *testing.T) {
	if budget.Race {
		// Its screens load thumbnails against the wall clock, which -race
		// slows past settleLoads' wait; the budgets hook runs it without.
		t.Skip("the race detector slows the loads it waits for")
	}
	for _, tc := range idleCases {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.screen(t)
			s.steady()
			// The equalizer only repaints (Painter.After), which builds
			// nothing: its frames show in the pixels.
			before := slices.Clone(s.tt.Image().Pix)
			s.builds = 0
			s.tt.Advance(tc.quiet)
			moved := s.builds > 0 || s.tt.FramePending() || !bytes.Equal(before, s.tt.Image().Pix)
			switch {
			case moved && !tc.moves:
				t.Errorf("drew while idle: %d builds, frame pending %v", s.builds, s.tt.FramePending())
			case !moved && tc.moves:
				t.Error("drew nothing while the equalizer moves")
			case tc.moves && s.builds > 1:
				// The position's step builds; the equalizer only repaints.
				t.Errorf("%d builds in %v, more than the position's step", s.builds, tc.quiet)
			}
		})
	}
}

// framesPerMinute counts the frames a minute of s playing from pos asks
// for, each drawn when the previous one asked.
func framesPerMinute(p *progress, s *api.State, pos float64) int {
	asked := 0
	for end := pos + 60; pos < end; asked++ {
		next := p.nextFrame(s, pos, 0, true)
		if next <= 0 {
			break
		}
		pos += next.Seconds()
	}
	return asked
}

func TestBudgetPlayingFrames(t *testing.T) {
	for _, tc := range []struct {
		name                      string
		playing, focused, visible bool
		want                      int
	}{
		{"focused", true, true, true, 60},
		{"unfocused", true, false, true, 12},
		{"hidden", true, true, false, 0},
		{"paused", false, true, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := api.State{Playing: tc.playing, Current: "s", Duration: 200}
			var p progress
			p.setFocused(tc.focused)
			p.setShown(tc.visible)
			if got := framesPerMinute(&p, &s, 30); got != tc.want {
				t.Errorf("%d frames a minute, want %d", got, tc.want)
			}
		})
	}
}

func TestBudgetHelpers(t *testing.T) {
	a := helperApp(t)
	for _, tc := range helperCases {
		t.Run(tc.name, func(t *testing.T) {
			i := 0
			budget.Allocs(t, tc.limit, 100, func() {
				tc.call(a, i)
				i++
			})
		})
	}
}

func TestBudgetMemo(t *testing.T) {
	a := helperApp(t)
	for _, tc := range memoCases {
		t.Run(tc.name, func(t *testing.T) {
			budget.Allocs(t, 0, 100, func() { tc.get(a) })
			budget.Allocs(t, tc.miss, 20, func() {
				a.memo = viewMemo{}
				tc.get(a)
			})
		})
	}
}
