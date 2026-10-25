// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/sources/mocks"
	"github.com/nicholas-fedor/gofi/internal/sources/roster"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/tracks"
)

// trackSource returns a connected source with key and name that browses through browser.
func trackSource(key, name string, browser sources.Browser) roster.Source {
	return roster.Source{
		Browser: browser, Searcher: nil, Err: nil, Key: key, Name: name, Kind: key, Status: accounts.StatusConnected,
		InSearch: true,
	}
}

// listingTracks returns a browser that lists n tracks of the source with key and reports total.
func listingTracks(t *testing.T, key string, n, total int) *designtest.TracksBrowser {
	t.Helper()

	return &designtest.TracksBrowser{
		Browser: sourcemocks.NewMockBrowser(t), Err: nil, Listing: designtest.TrackListing(key, n), Queries: nil,
		Total: total,
	}
}

// newGlueTracks returns a Tracks view as the model makes it, with rows visible rows over a source
// set of srcs of its own, with the first active. Favorites only lists liked, or nothing when it
// is nil. A controller mock with no expectations drives it. The view has not been opened, so it
// lists nothing yet.
//
// Parameters:
//   - t: the test.
//   - rows: how many rows the list shows.
//   - liked: what lists the favorite tracks, or nil while gofi keeps no favorites.
//   - srcs: the sources.
//
// Returns:
//   - *tracks.State: the view.
//   - *sourceSet: the source set it lists under.
//   - *mocks.MockControls: the controller mock.
func newGlueTracks(t *testing.T, rows int, liked sources.TrackBrowser, srcs ...roster.Source) (
	*tracks.State, *sourceSet, *mocks.MockControls,
) {
	t.Helper()

	set := newSourceSet(t.Context(), srcs)
	ctrl := mocks.NewMockControls(t)
	log := zerolog.Nop()

	var favs func(key string) sources.TrackBrowser
	if liked != nil {
		favs = func(string) sources.TrackBrowser { return liked }
	}

	state := tracks.New(tracks.Deps{
		Lineup: tracksSourceSet{set: set}, Ctrl: ctrl, Favorites: favs, Call: testCall(t),
		Load: func(
			string, uint64, func(ctx context.Context) ([]playback.Item, error),
			func(ctx context.Context, items []playback.Item) error,
		) tea.Cmd {
			require.Fail(t, "the test loads no album")

			return nil
		},
		Log: &log,
	})

	require.Nil(t, state.Resize(rows), "a view that is not open asks nothing")

	return state, set, ctrl
}

// glueTracksSource returns a source set's active source as the Tracks view lists it.
//
// Parameters:
//   - set: the source set.
//
// Returns:
//   - *tracks.Source: the source, or nil when there is none.
func glueTracksSource(set *sourceSet) *tracks.Source {
	src, ok := set.active()
	if !ok {
		return nil
	}

	return &tracks.Source{Browser: src.Browser, Err: src.Err, Key: src.Key, Name: src.Name}
}

// landGlueTrackPages runs cmd and every command the pages it delivers start, landing each page in
// state, until no command is left. It unpacks batches, as the program would.
//
// Parameters:
//   - t: the test.
//   - state: the view.
//   - cmd: the first command, or nil.
func landGlueTrackPages(t *testing.T, state *tracks.State, cmd tea.Cmd) {
	t.Helper()

	pending := []tea.Cmd{cmd}
	for len(pending) > 0 {
		next := pending[0]
		pending = pending[1:]

		if next == nil {
			continue
		}

		msg := next()
		if batch, ok := msg.(tea.BatchMsg); ok {
			pending = append(pending, batch...)

			continue
		}

		follow, ok := state.Update(msg)
		require.True(t, ok, "%T is the view's", msg)

		pending = append(pending, follow)
	}
}

// boardTrackView returns the Tracks view the 120x36 board shows: the local files, with the
// board's first page landed, the total of 8,412 tracks and the cursor on Reckoner. The second
// page the view asks for stays in flight.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *tracks.State: the view.
func boardTrackView(t *testing.T) *tracks.State {
	t.Helper()

	browser := &designtest.TracksBrowser{
		Browser: sourcemocks.NewMockBrowser(t), Err: nil, Listing: designtest.BoardTracks(), Queries: nil,
		Total: designtest.TracksTotal,
	}
	state, set, _ := newGlueTracks(t, listRows(36), nil, trackSource(sources.LocalKey, localName, browser))

	cmd := state.Open(glueTracksSource(set))
	require.NotNil(t, cmd)

	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		msg = batch[0]()
	}

	follow, ok := state.Update(msg)
	require.True(t, ok)
	require.Nil(t, follow, "the rows around the cursor have loaded")

	picked, ok := state.Click(tracks.RowZone{Index: designtest.TracksCursor})
	require.True(t, ok)
	require.Nil(t, picked)

	return state
}

// TestTracksMenus covers the pickers of the Tracks panel: the source and the order with their
// names in a wide panel, without them in a narrow one, Favorites only in the order's place while
// it is chosen, and none before the view lists a source.
func TestTracksMenus(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	state := boardTrackView(t)

	// texts returns the texts of the pickers of a panel width wide.
	texts := func(width int) []string {
		all := make([]string, 0, 5)

		for _, seg := range tracksMenus(state, &view{}, width, pal) {
			all = append(all, seg.Text)
		}

		return all
	}

	assert.Equal(t, []string{"Local ▾", " · ", "Artist ▾"}, texts(layout.CompactMinWidth))
	assert.Equal(t, []string{"source ", "Local ▾", " · ", "sort ", "Artist ▾"}, texts(layout.FullMinWidth-layout.SidebarWidth))

	fresh, _, _ := newGlueTracks(t, listRows(36), nil)
	assert.Empty(t, tracksMenus(fresh, &view{}, layout.CompactMinWidth, pal))
}

// TestDrawTracksTab covers the Tracks panel reproducing the main panel of the 120x36 Tracks board
// cell for cell, with the source picker marked for a click.
func TestDrawTracksTab(t *testing.T) {
	t.Parallel()

	area := layout.Rect{Col: layout.SidebarWidth, Row: fullTop, Width: layout.FullMinWidth - layout.SidebarWidth, Height: panelHeight(36)}
	want := designtest.Region(t, "tracks-120x36.txt", &area)
	st := designtest.TracksPlayback()
	pal := designtest.Palette(t)
	vw := view{tracks: boardTrackView(t), sort: newSortMenu()}
	panel := layout.Rect{Col: 0, Row: 0, Width: area.Width, Height: area.Height}

	cv := canvas.New(area.Width, area.Height, pal.Base)
	drawTracksTab(cv, &panel, &st, &vw, pal)

	assert.Equal(t, want, strings.Split(cv.Plain(), "\n"))
	assert.True(t, slices.ContainsFunc(cv.Zones(), func(zone canvas.Zone) bool { return zone.Tag == sourcePickerZone{} }),
		"the picker takes clicks")
}

// TestTracksInModel covers the Tracks view in the model: 3 opens it on the active source's first
// page, the end key pages to the last track and enter plays it, the playback keys keep their
// meaning there, and ] lists the next source from the top.
func TestTracksInModel(t *testing.T) {
	t.Parallel()

	const total = 150

	files := &designtest.TracksBrowser{
		Browser: listingBrowser(sources.LocalKey, 3, 3), Err: nil, Listing: designtest.TrackListing(sources.LocalKey, total),
		Queries: nil, Total: total,
	}
	server := &designtest.TracksBrowser{
		Browser: listingBrowser("server:1", 3, 3), Err: nil, Listing: designtest.TrackListing("server:1", 5), Queries: nil,
		Total: 5,
	}
	m, ctrl := tabsModel(t, layout.CompactMinWidth, layout.CompactMinHeight, files, server)

	pressAndLoad(t, m, keyRune('3'))
	require.Equal(t, tabTracks, m.view.tab)
	assert.Equal(t, []int{0}, files.Offsets())
	assert.Contains(t, plainFrame(m), "╭─ Tracks 150")

	pressAndLoad(t, m, keyRune('G'))
	assert.Equal(t, total-1, m.view.tracks.Cursor())
	assert.Equal(t, []int{0, paging.DefaultPageSize}, files.Offsets(), "the end key loads the last page")

	last := playback.ItemOf(files.Listing[total-1])

	ctrl.EXPECT().Play(mock.Anything, []playback.Item{last}, 0).Return(nil).Once()
	ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()

	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	pressAndLoad(t, m, keyCode(tea.KeySpace))

	pressAndLoad(t, m, keyRune(']'))

	assert.Equal(t, "server 1", m.view.tracks.Source())
	assert.Equal(t, 0, m.view.tracks.Cursor(), "the next source lists from the top")
	assert.Equal(t, []int{0}, server.Offsets())
	assert.Contains(t, plainFrame(m), "╭─ Tracks 5")
}

// TestTracksAddAlbum covers A in the Tracks view: it adds the album of the track under the
// cursor, loaded from the listed source with each item's place on the album, as A does on a
// track in the Artists view, and the load sets the source's status. A track that names no album
// adds nothing.
func TestTracksAddAlbum(t *testing.T) {
	t.Parallel()

	albums := listingBrowser(sources.LocalKey, 3, 3)
	albums.tracks = designtest.TrackListing(sources.LocalKey, 2)
	albums.tracks[0].Number, albums.tracks[1].Number = 1, 2

	files := &designtest.TracksBrowser{
		Browser: albums, Err: nil, Listing: designtest.TrackListing(sources.LocalKey, 3), Queries: nil, Total: 3,
	}
	files.Listing[1].AlbumRef = "al-1"

	m, ctrl := tabsModel(t, layout.CompactMinWidth, layout.CompactMinHeight, files)

	pressAndLoad(t, m, keyRune('3'))
	require.Equal(t, tabTracks, m.view.tab)

	_, cmd := m.Update(keyRune('A'))
	assert.Nil(t, cmd, "the first track names no album")

	want := sources.QueueItems(albums.tracks)
	require.Equal(t, 2, want[1].TrackCount)

	ctrl.EXPECT().Add(mock.Anything, want).Return(nil).Once()

	pressAndLoad(t, m, keyRune('j'))
	pressAndLoad(t, m, keyRune('A'))

	assert.Equal(t, []string{"al-1"}, albums.refs)
	assert.Equal(t, accounts.StatusConnected, m.lineup.all()[0].Status)
}

// TestTrackRowZones covers the rows of the Tracks view: a click selects a track, the wheel moves
// the cursor, and a double-click plays from the track.
func TestTrackRowZones(t *testing.T) {
	t.Parallel()

	r := rigOver(t, 120, 36, &designtest.TracksBrowser{
		Browser: listingBrowser(sources.LocalKey, 30, 30), Err: nil, Listing: designtest.BoardTracks(), Queries: nil,
		Total: designtest.TracksTotal,
	}, nil)

	r.clickText(t, "♪ Tracks", 0)
	r.clickText(t, "Reckoner", 0)
	assert.Equal(t, 4, r.m.view.tracks.Cursor())

	col, row := r.cellOf(t, "Reckoner", 0)
	r.wheel(t, col, row, tea.MouseWheelUp)
	assert.Equal(t, 3, r.m.view.tracks.Cursor())

	r.ctrl.EXPECT().Play(mock.Anything, mock.MatchedBy(func(items []playback.Item) bool {
		return len(items) > 0 && items[0].Title == "Glory Box"
	}), 0).Return(nil).Once()

	col, row = r.cellOf(t, "Glory Box", 0)
	r.doubleClick(t, col, row)
}
