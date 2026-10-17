// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/artists"
)

// newGlueArtists returns the Artists view over the browsers as the model makes it, the first
// being the local files and the others servers, listing under a source set of its own before it
// first opens. Its work runs at once under the test's context, and a mock controller with no
// expectations drives it.
//
// Parameters:
//   - t: the test.
//   - rows: how many list rows each column shows.
//   - browsers: the browsers of the sources, in display order.
//
// Returns:
//   - *artists.State: the view.
//   - *sourceSet: the source set it lists under.
//   - *mocks.MockControls: the controller mock.
func newGlueArtists(
	t *testing.T, rows int, browsers ...sources.Browser,
) (*artists.State, *sourceSet, *mocks.MockControls) {
	t.Helper()

	list := make([]Source, 0, len(browsers))
	for i, browser := range browsers {
		key, name := sources.LocalKey, localName
		if i > 0 {
			key, name = "server:"+strconv.Itoa(i), "server "+strconv.Itoa(i)
		}

		list = append(list, Source{
			Browser: browser, Searcher: nil, Err: nil, Key: key, Name: name, Kind: key,
			Status: StatusUnchecked, InSearch: true,
		})
	}

	set := newSourceSet(t.Context(), list)
	ctrl := mocks.NewMockControls(t)
	log := zerolog.Nop()
	run := testRun(t)

	s := artists.New(artists.Deps{
		Lineup: artistsSourceSet{set: set},
		Ctrl:   ctrl,
		Order:  func() sources.AlbumSort { return sources.SortYear },
		Call:   testCall(t),
		Load: func(
			key string, gen uint64, items func(ctx context.Context) ([]playback.Item, error),
			act func(ctx context.Context, items []playback.Item) error,
		) tea.Cmd {
			return run(func(ctx context.Context) tea.Msg {
				loaded, err := items(ctx)
				if err != nil {
					return tracksMsg{loadErr: err, playErr: nil, key: key, gen: gen, playlist: false}
				}

				return tracksMsg{loadErr: nil, playErr: act(ctx, loaded), key: key, gen: gen, playlist: false}
			})
		},
		Log: &log,
	})
	s.Resize(rows)

	return s, set, ctrl
}

// openGlueArtists opens a view newGlueArtists made on its source set's active source, as the
// model does.
//
// Parameters:
//   - s: the view.
//   - set: the source set it lists under.
//
// Returns:
//   - tea.Cmd: the commands for the first pages.
func openGlueArtists(s *artists.State, set *sourceSet) tea.Cmd {
	src, ok := set.active()
	if !ok {
		return s.Open(nil)
	}

	return s.Open(&artists.Source{Browser: src.Browser, Key: src.Key, Name: src.Name})
}

// settleGlueArtists runs cmd and every command the messages it delivers start, feeding the
// Artists view's own messages to s, until no command is left. It unpacks batches, as the
// program would.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - cmd: the first command, or nil.
//
// Returns:
//   - []tea.Msg: the messages that were not the view's, such as a tracksMsg, in order.
func settleGlueArtists(t *testing.T, s *artists.State, cmd tea.Cmd) []tea.Msg {
	t.Helper()

	pending := []tea.Cmd{cmd}

	var others []tea.Msg

	for len(pending) > 0 {
		next := pending[0]
		pending = pending[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case nil:
			// The command delivered nothing.
		case tea.BatchMsg:
			pending = append(pending, msg...)
		default:
			follow, ok := s.Update(msg)
			if !ok {
				others = append(others, msg)
			}

			pending = append(pending, follow)
		}
	}

	return others
}

// artistsBoardState returns the Artists view as the Artists board shows it: the local files
// listed, Massive Attack under the artist cursor, and Mezzanine under the album cursor with the
// Albums column in focus.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *artists.State: the view.
//   - *mocks.MockControls: the controller mock.
//   - *designtest.ArtistsBrowser: the local files.
func artistsBoardState(t *testing.T) (*artists.State, *mocks.MockControls, *designtest.ArtistsBrowser) {
	t.Helper()

	files := designtest.ArtistsBoard()
	s, set, ctrl := newGlueArtists(t, artists.Rows(listRows(36)), files)

	settleGlueArtists(t, s, openGlueArtists(s, set))

	keys := make([]string, 0, designtest.ArtistsArtistRow+3)
	for range designtest.ArtistsArtistRow {
		keys = append(keys, keymap.Down)
	}

	for _, key := range append(keys, keymap.Right, "j", "j") {
		cmd, ok := s.Key(key)
		require.True(t, ok, "the view takes %s", key)

		settleGlueArtists(t, s, cmd)
	}

	return s, ctrl, files
}

// TestArtistsMenus covers the source picker of the Artists panel: a wide panel naming it, a
// narrow one showing the source alone, and a view that has listed nothing showing none.
func TestArtistsMenus(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	s, _, _ := artistsBoardState(t)

	wideMenus := artistsMenus(s, &sourceMenu{}, layout.FullMinWidth-sidebarWidth, pal)
	require.Len(t, wideMenus, 2)
	assert.Equal(t, sourcePrefix, wideMenus[0].Text)
	assert.Equal(t, "Local ▾", wideMenus[1].Text)

	narrow := artistsMenus(s, &sourceMenu{}, layout.CompactMinWidth, pal)
	require.Len(t, narrow, 1)
	assert.Equal(t, "Local ▾", narrow[0].Text)

	fresh, _, _ := newGlueArtists(t, artists.Rows(listRows(36)), designtest.ArtistsBoard())
	assert.Empty(t, artistsMenus(fresh, &sourceMenu{}, layout.CompactMinWidth, pal))
}

// TestDrawArtistsTab covers the Artists panel reproducing the main panel of the Artists board cell
// for cell, with the source picker in its top border, and the source menu over it while it is
// open, with the picker marked for a click.
func TestDrawArtistsTab(t *testing.T) {
	t.Parallel()

	area := layout.Rect{Col: sidebarWidth, Row: fullTop, Width: layout.FullMinWidth - sidebarWidth, Height: panelHeight(36)}
	want := designtest.Region(t, "artists-120x36.txt", &area)
	vw := designView(t, "artists-120x36")
	item := designtest.MezzanineTracks()[5].Item()
	st := playback.State{Queue: []playback.Entry{{ID: 1, Item: item}}, Current: 1, Status: playback.StatusPlaying}
	pal := designtest.Palette(t)
	panel := layout.Rect{Col: 0, Row: 0, Width: area.Width, Height: area.Height}

	cv := canvas.New(area.Width, area.Height, pal.Base)
	drawArtistsTab(cv, &panel, &st, &vw, pal)

	rows := strings.Split(cv.Plain(), "\n")
	require.Len(t, rows, len(want))

	for i, row := range rows {
		assert.Equal(t, want[i], row, "board row %d", fullTop+i)
	}

	assert.True(t, slices.ContainsFunc(cv.Zones(), func(zone canvas.Zone) bool { return zone.Tag == sourcePickerZone{} }),
		"the picker takes clicks")

	vw.menu = sourceMenu{entries: designMenu(), cursor: 0, open: true}
	cv = canvas.New(area.Width, area.Height, pal.Base)
	drawArtistsTab(cv, &panel, &st, &vw, pal)
	assert.Contains(t, cv.Plain(), "Jellyfin", "the source menu shows over the panel")
}

// TestArtistsFavoriteKeys covers the keys the Artists view asks the favorites about: its
// artists, the picked artist's albums and the picked album's tracks, and the marks reading
// each kind's key.
func TestArtistsFavoriteKeys(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)
	keys := artistsFavoriteKeys(nil, s)

	listed := slices.Collect(s.Artists())
	albums := slices.Collect(s.Albums())
	tracks := slices.Collect(s.Tracks())
	require.Len(t, keys, len(listed)+len(albums)+len(tracks))

	marks := &favoriteMarks{}
	marks.set(artistMark(&listed[0]), true)
	marks.set(albumMark(&albums[1]), true)
	marks.set(trackMark(tracks[2].Source, tracks[2].Ref), true)

	favs := artistsFavorites{marks: marks}
	assert.True(t, favs.Artist(&listed[0]))
	assert.False(t, favs.Artist(&listed[1]))
	assert.True(t, favs.Album(&albums[1]))
	assert.False(t, favs.Album(&albums[0]))
	assert.True(t, favs.Track(&tracks[2]))
	assert.False(t, favs.Track(&tracks[0]))
}

// TestArtistsRow covers the row the keys act on in the Artists view: the album under the cursor
// of the Albums column, the artist of the Artists column, and the track of the Tracks column,
// each of its kind.
func TestArtistsRow(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)

	row, ok := artistsRow(s)
	require.True(t, ok)
	assert.Equal(t, favorites.KindAlbum, row.kind)
	assert.Equal(t, "Mezzanine", row.album.Title)

	settleGlueArtists(t, s, keyOf(t, s, keymap.Left))
	row, ok = artistsRow(s)
	require.True(t, ok)
	assert.Equal(t, favorites.KindArtist, row.kind)
	assert.Equal(t, "Massive Attack", row.artist.Name)

	settleGlueArtists(t, s, keyOf(t, s, keymap.Right))
	settleGlueArtists(t, s, keyOf(t, s, keymap.Right))
	row, ok = artistsRow(s)
	require.True(t, ok)
	assert.Equal(t, favorites.KindTrack, row.kind)
	assert.Equal(t, "Angel", row.track.Title)

	fresh, _, _ := newGlueArtists(t, artists.Rows(listRows(36)), designtest.ArtistsBoard())
	_, ok = artistsRow(fresh)
	assert.False(t, ok, "no row has loaded")
}

// keyOf hands a key the Artists view takes to it.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts.
func keyOf(t *testing.T, s *artists.State, key string) tea.Cmd {
	t.Helper()

	cmd, ok := s.Key(key)
	require.True(t, ok, "the view takes %s", key)

	return cmd
}

// TestArtistsAlbumOrder covers the model's Artists view listing one artist's albums in the Albums
// tab's order for them, read at every pick, as the active source offers it: the local files keep
// no play counts, so most played lists as the most recently added.
func TestArtistsAlbumOrder(t *testing.T) {
	t.Parallel()

	files := designtest.ArtistsBoard()
	m, _ := tabsModel(t, layout.FullMinWidth, 36, files)

	pressAndLoad(t, m, keyRune('1'))
	m.view.sort.offer(local.AlbumSorts())

	m.view.sort.artist = sources.SortName
	pressAndLoad(t, m, keyCode(tea.KeyDown))
	require.NotEmpty(t, files.AlbumQueries)
	assert.Equal(t, sources.SortName, files.AlbumQueries[len(files.AlbumQueries)-1].Sort)

	m.view.sort.artist = sources.SortPlays
	pressAndLoad(t, m, keyCode(tea.KeyDown))
	assert.Equal(t, sources.SortAdded, files.AlbumQueries[len(files.AlbumQueries)-1].Sort,
		"the local files keep no play counts")
}

// TestArtistsInModel covers the Artists view in the model: 1 opens it on the active source's
// artists, the arrows move between its columns rather than seek, enter on a track plays its album
// from it, and ], ctrl+r and a source menu choice list the new generation from the top.
func TestArtistsInModel(t *testing.T) {
	t.Parallel()

	files, server := designtest.ArtistsBoard(), designtest.ArtistsBoard()
	m, ctrl := tabsModel(t, layout.FullMinWidth, 36, files, server)

	pressAndLoad(t, m, keyRune('1'))
	require.Equal(t, tabArtists, m.view.tab)

	assert.Len(t, slices.Collect(m.view.artists.Artists()), paging.DefaultPageSize)
	assert.Contains(t, plainFrame(m), "╭─ Artists 336")

	// The mock expects no seek, so an arrow that seeks fails the test.
	pressAndLoad(t, m, keyCode(tea.KeyLeft))

	for range designtest.ArtistsArtistRow {
		pressAndLoad(t, m, keyCode(tea.KeyDown))
	}

	assert.Equal(t, []string{tabArtists.title(), "Massive Attack"}, crumbsOf(&m.view))

	for _, key := range []tea.KeyPressMsg{keyCode(tea.KeyRight), keyRune('j'), keyRune('j'), keyCode(tea.KeyRight)} {
		pressAndLoad(t, m, key)
	}

	require.Equal(t, artists.PaneTracks, m.view.artists.Focus())

	ctrl.EXPECT().Play(mock.Anything, sources.QueueItems(designtest.MezzanineTracks()), 1).Return(nil).Once()

	pressAndLoad(t, m, keyRune('j'))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	// steps lists each source key with the source the view lists after it and its browser.
	steps := []struct {
		browser *designtest.ArtistsBrowser
		keys    []tea.KeyPressMsg
		name    string
	}{
		{keys: []tea.KeyPressMsg{keyRune(']')}, name: "server 1", browser: server},
		{keys: []tea.KeyPressMsg{ctrlKey('r')}, name: "server 1", browser: server},
		{keys: []tea.KeyPressMsg{ctrlKey('s'), keyRune('k'), keyCode(tea.KeyEnter)}, name: localName, browser: files},
	}

	for _, step := range steps {
		_, before := m.lineup.generation()
		asked := len(step.browser.ArtistQueries)

		for _, key := range step.keys {
			pressAndLoad(t, m, key)
		}

		_, gen := m.lineup.generation()

		assert.Greater(t, gen, before, "the key starts a new generation")
		assert.Greater(t, len(step.browser.ArtistQueries), asked, "the view lists the new generation")
		assert.Equal(t, step.name, m.view.artists.Source())
		assert.Equal(t, artists.PaneArtists, m.view.artists.Focus(), "the view starts from the top")
		assert.Equal(t, 0, m.view.artists.Cursor(artists.PaneArtists), "the view starts from the top")
		assert.Len(t, slices.Collect(m.view.artists.Artists()), paging.DefaultPageSize)
	}
}

// TestArtistsRowZones covers the columns of the Artists view: a click on an artist selects it
// and lists its albums, a click on an album moves the focus there and lists its tracks, the
// wheel moves the cursor of the column under it, and a double-click on a track plays the album
// from it.
func TestArtistsRowZones(t *testing.T) {
	t.Parallel()

	r := rigOver(t, 120, 36, designtest.ArtistsBoard(), nil)
	view := r.m.view.artists

	r.clickText(t, "♫ Artists", 0)
	r.clickText(t, "Massive Attack", 0)
	assert.Equal(t, designtest.ArtistsArtistRow, view.Cursor(artists.PaneArtists))
	assert.Equal(t, artists.PaneArtists, view.Focus())

	r.clickText(t, "Mezzanine", 0)
	assert.Equal(t, designtest.ArtistsAlbumRow, view.Cursor(artists.PaneAlbums))
	assert.Equal(t, artists.PaneAlbums, view.Focus())

	col, row := r.cellOf(t, "Air", 0)
	r.wheel(t, col, row, tea.MouseWheelDown)
	assert.Equal(t, artists.PaneArtists, view.Focus(), "the wheel moves the focus to its column")
	assert.Equal(t, designtest.ArtistsArtistRow+1, view.Cursor(artists.PaneArtists))

	col, row = r.cellOf(t, "Massive Attack", 0)
	r.click(t, col, row)
	r.clickText(t, "Mezzanine", 0)

	r.ctrl.EXPECT().Play(mock.Anything, mock.AnythingOfType("[]playback.Item"), 2).Return(nil).Once()

	col, row = r.cellOf(t, "Teardrop", 0)
	r.doubleClick(t, col, row)
	assert.Equal(t, artists.PaneTracks, view.Focus())
}
