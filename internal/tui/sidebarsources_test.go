// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	albumsview "github.com/nicholas-fedor/gofi/internal/tui/panel/albums"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// ctrlKey builds the key press for ctrl and a letter.
func ctrlKey(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl}
}

// menuModel builds an 80x24 model over the local files and two servers, with the local files'
// first page loaded.
//
// Returns:
//   - *Model: the model.
//   - []*fakeBrowser: the browsers of the local files and the two servers, in display order.
func menuModel(t *testing.T) (*Model, []*fakeBrowser) {
	t.Helper()

	browsers := []*fakeBrowser{
		listingBrowser(source.LocalKey, 40, 40), listingBrowser("server:1", 30, 30), listingBrowser("server:2", 20, 20),
	}

	m, _ := browsingModel(t, browsers...)

	_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	drain(t, m, cmd)

	return m, browsers
}

// TestMenuKeys covers the keys of the source menu:
//   - ctrl+s opens it on the active source.
//   - the movement keys move its cursor within the sources.
//   - esc and ctrl+s close it without a switch.
func TestMenuKeys(t *testing.T) {
	t.Parallel()

	m, _ := menuModel(t)
	_, gen := m.lineup.Generation()

	assert.Equal(t, "ctrl+s", ctrlKey('s').String())

	press(t, m, ctrlKey('s'))
	require.True(t, m.view.albums.Menu())

	for _, name := range []string{localName, "server 1", "server 2"} {
		assert.Contains(t, plainFrame(m), name)
	}

	// The cursor goes down to the last source, stays there, and comes back up past the first.
	for _, key := range []tea.KeyPressMsg{
		keyRune('j'), {Code: tea.KeyDown}, keyRune('j'), keyRune('k'), {Code: tea.KeyUp}, keyRune('k'),
	} {
		press(t, m, key)
	}

	drain(t, m, send(m, tea.KeyPressMsg{Code: tea.KeyEnter}))

	_, same := m.lineup.Generation()
	assert.Equal(t, gen, same, "the cursor is back on the active source, which enter keeps")

	press(t, m, ctrlKey('s'))

	press(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.False(t, m.view.albums.Menu(), "esc closes the menu")

	press(t, m, ctrlKey('s'))
	press(t, m, keyRune('j'))
	press(t, m, ctrlKey('s'))
	assert.False(t, m.view.albums.Menu(), "ctrl+s closes the menu")

	_, after := m.lineup.Generation()
	assert.Equal(t, gen, after, "closing switches nothing")
	assert.Equal(t, localName, m.view.albums.Source())
}

// TestMenuSelect covers enter making the source under the cursor active. The menu closes, and a new
// generation cancels the old requests. The new source lists from its first album. Enter on the
// active source only closes the menu.
func TestMenuSelect(t *testing.T) {
	t.Parallel()

	m, browsers := menuModel(t)
	_, gen := m.lineup.Generation()

	drain(t, m, clickAlbums(t, m.view.albums, albumsview.RowZone{Index: 7}))

	press(t, m, ctrlKey('s'))
	press(t, m, keyRune('j'))
	press(t, m, keyRune('j'))
	pressAndLoad(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})

	assert.False(t, m.view.albums.Menu())
	assert.Equal(t, "server 2", m.view.albums.Source())
	assert.Equal(t, 0, m.view.albums.Cursor())
	assert.Empty(t, browsers[1].queries, "the source between is not asked")
	assert.Equal(t, []int{0}, browsers[2].offsets())

	length, more := m.view.albums.Length()
	assert.Equal(t, 20, length)
	assert.False(t, more)

	_, next := m.lineup.Generation()
	assert.Equal(t, gen+1, next)

	press(t, m, ctrlKey('s'))

	drain(t, m, send(m, tea.KeyPressMsg{Code: tea.KeyEnter}))
	assert.False(t, m.view.albums.Menu())

	_, same := m.lineup.Generation()
	assert.Equal(t, next, same, "the cursor opens on the new source, and choosing it keeps the generation")
}

// TestMenuTakesKeys covers the open menu taking every key press. List, tab, source and playback
// keys do nothing, and ctrl+r does not refresh. The quit keys still quit. The controller mock has
// no expectations, so a key that reached it would fail the test.
func TestMenuTakesKeys(t *testing.T) {
	t.Parallel()

	m, browsers := menuModel(t)
	_, gen := m.lineup.Generation()

	press(t, m, ctrlKey('s'))

	for _, key := range []tea.KeyPressMsg{
		keyRune(']'), keyRune('['), keyRune('3'), keyRune('G'), keyRune('a'), keyRune('n'),
		{Code: tea.KeySpace},
		ctrlKey('r'),
	} {
		assert.Nil(t, press(t, m, key), key.String())
	}

	assert.True(t, m.view.albums.Menu())
	assert.Equal(t, panelview.TabAlbums, m.view.tab)
	assert.Equal(t, 0, m.view.albums.Cursor())
	assert.Len(t, browsers[0].queries, 1, "nothing was asked again")

	_, after := m.lineup.Generation()
	assert.Equal(t, gen, after)

	assert.Equal(t, tea.QuitMsg{}, press(t, m, keyRune('q')))
	assert.Equal(t, tea.QuitMsg{}, press(t, m, ctrlKey('c')))
}

// TestMenuOpensOnBrowseTabs covers ctrl+s opening the menu on the Albums, Artists and Tracks tabs,
// whose parts have a source picker. ctrl+s does nothing on another tab or in the mini player. A
// resize out of the compact layout closes the open menu, which only that layout draws.
func TestMenuOpensOnBrowseTabs(t *testing.T) {
	t.Parallel()

	m, _ := menuModel(t)

	press(t, m, tabPress(panelview.TabQueue))
	press(t, m, ctrlKey('s'))
	assert.False(t, m.view.menuOpen(), "the Queue tab has no source picker")

	// The compact layout has no sidebar, so only the open menu names the second server.
	for _, key := range []rune{'1', '3'} {
		press(t, m, keyRune(key))
		press(t, m, ctrlKey('s'))
		assert.True(t, m.view.menuOpen(), "tab %c", key)
		assert.Contains(t, plainFrame(m), "server 2", "tab %c draws the menu", key)

		press(t, m, keyCode(tea.KeyEscape))
		require.False(t, m.view.menuOpen())
	}

	press(t, m, keyRune('2'))
	press(t, m, ctrlKey('s'))
	require.True(t, m.view.albums.Menu())

	m.Update(tea.WindowSizeMsg{Width: 37, Height: 12})
	assert.False(t, m.view.albums.Menu(), "the mini player draws no menu")

	press(t, m, ctrlKey('s'))
	assert.False(t, m.view.albums.Menu())
}

// TestMenuLiveUpdates covers the open menu showing statuses and counts as they change: a server
// that fails its first page reads offline, and once its listing tells its total, the count
// shows. The local files show their count from the start.
func TestMenuLiveUpdates(t *testing.T) {
	t.Parallel()

	// The refused credentials warn of the server, and the warning's timer runs on the bubble's
	// clock as the commands drain.
	synctest.Test(t, func(t *testing.T) {
		m, browsers := menuModel(t)
		browsers[1].err = fmt.Errorf("albums: %w", source.ErrSignIn)

		press(t, m, ctrlKey('s'))
		press(t, m, keyRune('j'))
		pressAndLoad(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
		press(t, m, ctrlKey('s'))

		choices := m.runtime(panelview.TabAlbums).Lineup.Choices

		want := []sourcelist.Choice{
			{Key: "local", Name: localName, Count: 40, Status: source.StatusConnected, Counted: true},
			{Key: "server:1", Name: "server 1", Count: 0, Status: source.StatusSignIn, Counted: false},
			{Key: "server:2", Name: "server 2", Count: 0, Status: source.StatusUnchecked, Counted: false},
		}

		assert.Equal(t, want, choices())
		assert.Contains(t, plainFrame(m), "▲ server 1  sign in")

		browsers[1].err = fmt.Errorf("albums: %w", errRefused)
		drain(t, m, m.refreshSource())

		want[1].Status = source.StatusOffline
		assert.Equal(t, want, choices(), "a later outcome shows while the menu is open")
		assert.Contains(t, plainFrame(m), "× server 1  offline")

		browsers[1].err = nil
		drain(t, m, m.refreshSource())

		want[1].Status, want[1].Count, want[1].Counted = source.StatusConnected, 30, true
		assert.Equal(t, want, choices())
		assert.Contains(t, plainFrame(m), "● server 1     30", "a count takes the cells of 1,046")
	})
}

// TestMenuEntries covers the entries listing every source in display order, with its status, its
// count once known, and a server's host.
func TestMenuEntries(t *testing.T) {
	t.Parallel()

	list := mockSources(t, 3)
	list[1].Status = source.StatusOffline
	list[2].Host = "music.home.lan"

	set := sourcelist.NewFollower(list)
	set.Tallied("s0", sourcelist.CountAlbums, 1046)
	set.Tallied("s2", sourcelist.CountAlbums, 0)

	assert.Equal(t, []sourcelist.Choice{
		{Key: "s0", Name: "source 0", Host: "", Count: 1046, Status: source.StatusUnchecked, Counted: true},
		{Key: "s1", Name: "source 1", Host: "", Count: 0, Status: source.StatusOffline, Counted: false},
		{Key: "s2", Name: "source 2", Host: "music.home.lan", Count: 0, Status: source.StatusUnchecked, Counted: true},
	}, set.SidebarChoices(sourcelist.CountAlbums))

	assert.Empty(t, sourcelist.NewFollower(nil).SidebarChoices(sourcelist.CountAlbums))
}

// plainFrame draws the model's current frame as plain text.
func plainFrame(m *Model) string {
	return render(m.width, m.height, &m.state, &m.view, &m.palette).Plain()
}

// countedBrowser is a browser whose albums, artists and tracks report their sizes, as the local
// files' index does. Each page holds blank rows, as many as fit, or fails.
type countedBrowser struct {
	// err fails the listing of failing when set.
	err error
	// failing is the kind of listing err fails.
	failing sourcelist.CountKind
	// albums, artists and tracks are the sizes the listings report.
	albums, artists, tracks int
}

// The counted browser lists albums, artists and tracks.
var (
	_ source.Browser       = (*countedBrowser)(nil)
	_ source.ArtistBrowser = (*countedBrowser)(nil)
	_ source.TrackBrowser  = (*countedBrowser)(nil)
)

// Albums reports the album count.
//
// Parameters:
//   - q: the page.
//
// Returns:
//   - catalog.Page[catalog.Album]: the page's blank albums, with the count as the total.
//   - error: err while the albums fail.
func (b *countedBrowser) Albums(_ context.Context, q catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	return catalog.Page[catalog.Album]{Items: blankRows[catalog.Album](b.albums, q.Offset, q.Limit), Total: b.albums},
		b.fails(sourcelist.CountAlbums)
}

// AlbumTracks lists nothing.
//
// Returns:
//   - []catalog.Track: nil.
//   - error: nil.
func (*countedBrowser) AlbumTracks(context.Context, string) ([]catalog.Track, error) {
	return nil, nil
}

// Artists reports the artist count.
//
// Parameters:
//   - q: the page.
//
// Returns:
//   - catalog.Page[catalog.Artist]: the page's blank artists, with the count as the total.
//   - error: err while the artists fail.
func (b *countedBrowser) Artists(_ context.Context, q catalog.ListQuery) (catalog.Page[catalog.Artist], error) {
	return catalog.Page[catalog.Artist]{Items: blankRows[catalog.Artist](b.artists, q.Offset, q.Limit), Total: b.artists},
		b.fails(sourcelist.CountArtists)
}

// Tracks reports the track count.
//
// Parameters:
//   - q: the page.
//
// Returns:
//   - catalog.Page[catalog.Track]: the page's blank tracks, with the count as the total.
//   - error: err while the tracks fail.
func (b *countedBrowser) Tracks(_ context.Context, q catalog.ListQuery) (catalog.Page[catalog.Track], error) {
	return catalog.Page[catalog.Track]{Items: blankRows[catalog.Track](b.tracks, q.Offset, q.Limit), Total: b.tracks},
		b.fails(sourcelist.CountTracks)
}

// fails returns err for the listing that fails.
//
// Parameters:
//   - kind: the listing asked for.
//
// Returns:
//   - error: err for the failing listing, or nil.
func (b *countedBrowser) fails(kind sourcelist.CountKind) error {
	if kind == b.failing {
		return b.err
	}

	return nil
}

// blankRows returns the blank rows of one page of a listing of total rows.
//
// Parameters:
//   - total: how many rows the listing holds.
//   - offset: how many rows come before the page.
//   - limit: the most rows the page holds.
//
// Returns:
//   - []T: the page's rows.
func blankRows[T any](total, offset, limit int) []T {
	return make([]T, min(max(total-offset, 0), limit))
}

// TestSidebarCountsFollowTheView covers the sidebar's counts following the open view through the
// model. The local files are counted from their index at startup. Then the artist, album, track and
// playlist counts show as the views open, and album counts show again in the Queue view.
func TestSidebarCountsFollowTheView(t *testing.T) {
	t.Parallel()

	files := &countedBrowser{err: nil, failing: 0, albums: 1046, artists: 336, tracks: 8412}
	m, _ := modelOver(t, files, listingBrowser("server:1", 10, 10))

	drain(t, m, m.Init())

	_, counted := m.follower.Tally(source.LocalKey, sourcelist.CountTracks)
	require.True(t, counted, "the local files are counted before any view lists them")

	drain(t, m, send(m, tea.WindowSizeMsg{Width: 120, Height: 36}))

	// localCount returns the count the sidebar shows for the local files, or -1 for none.
	localCount := func() int {
		if !m.view.lineup[0].Counted {
			return -1
		}

		return m.view.lineup[0].Count
	}

	for _, step := range []struct {
		key      rune
		expected int
	}{
		{key: '1', expected: 336},
		{key: '2', expected: 1046},
		{key: '3', expected: 8412},
		{key: '4', expected: -1},
		{key: '5', expected: 1046},
	} {
		drain(t, m, send(m, keyRune(step.key)))
		assert.Equal(t, step.expected, localCount(), "after %c", step.key)
	}

	server, counted := m.follower.Tally("server:1", sourcelist.CountArtists)
	assert.False(t, counted, "no server is asked only to count, %d", server)
}

// TestArtistListingCounts covers the Artists view counting a source's artists once the listing told
// how many it holds. It counts at once from a reported total, and after the last page of a listing
// that reports none, but not before it.
func TestArtistListingCounts(t *testing.T) {
	t.Parallel()

	// tests lists a listing with the count it leaves after its first page, or -1 for none.
	tests := []struct {
		name           string
		artists, total int
		expected       int
	}{
		{
			name: "reported total", artists: library.ArtistsCount, total: library.ArtistsCount,
			expected: library.ArtistsCount,
		},
		{name: "short listing", artists: 30, total: catalog.TotalUnknown, expected: 30},
		{name: "more to come", artists: library.ArtistsCount, total: catalog.TotalUnknown, expected: -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			files := library.ArtistsBoard()
			files.ArtistList, files.Total = files.ArtistList[:tt.artists], tt.total

			s, set, _ := newModelArtists(t, layout.PanelHeight(36), files)
			first, ok := s.Update(openModelArtists(s)())
			require.True(t, ok)

			settleModelArtists(t, s, first)

			_, albums := set.Total(source.LocalKey)
			assert.False(t, albums, "the source counts albums, not artists")

			count, counted := set.Tally(source.LocalKey, sourcelist.CountArtists)
			if !counted {
				count = -1
			}

			assert.Equal(t, tt.expected, count)
		})
	}
}

// TestTrackListingCounts covers the Tracks view counting a source's tracks once the listing reached
// its end. Here the listing reports no total, as a Subsonic server's does. The view never counts
// the favorites alone.
func TestTrackListingCounts(t *testing.T) {
	t.Parallel()

	browser := listingTracks(t, source.LocalKey, 30, catalog.TotalUnknown)
	liked := listingTracks(t, source.LocalKey, 3, 3)
	state, set, _ := newPartTracks(t, layout.PanelHeight(36), liked, trackSource(source.LocalKey, localName, browser))

	landTrackPages(t, state, state.Open())

	count, counted := set.Tally(source.LocalKey, sourcelist.CountTracks)
	require.True(t, counted)
	assert.Equal(t, 30, count)

	set.Forget(source.LocalKey)

	for _, key := range []string{keymap.SortMenu, keymap.Down} {
		cmd, ok := state.Key(key, "")
		require.True(t, ok)
		require.Nil(t, cmd)
	}

	chosen, _ := state.Key(keymap.Enter, "")
	landTrackPages(t, state, chosen)
	require.True(t, state.FavoritesOnly())

	_, counted = set.Tally(source.LocalKey, sourcelist.CountTracks)
	assert.False(t, counted, "the favorites alone are no track count")
}
