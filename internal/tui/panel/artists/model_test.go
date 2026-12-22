// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"
)

// fakeLineup is a lineup the Artists view lists from, with the first of its sources active, and
// which keeps the outcome and the artist count each source last reported.
type fakeLineup struct {
	// ctx is the current generation's context.
	ctx context.Context //nolint:containedctx // The generation's requests stop together when the next one starts.
	// cancel ends ctx.
	cancel context.CancelFunc
	// reports holds the outcome each source last reported in the current generation.
	reports map[string]error
	// tallies holds the artist count each source last reported.
	tallies map[string]int
	// list holds the sources, the active one first.
	list []source.Connection
	// gen is the current generation.
	gen uint64
}

// albumsBrowser is a source's browser that lists no artists, and records the album queries it is
// asked.
type albumsBrowser struct {
	// queries records the album queries, in order.
	queries []catalog.AlbumQuery
}

// The fakes serve the view.
var (
	_ view.Catalog   = (*fakeLineup)(nil)
	_ source.Browser = (*albumsBrowser)(nil)
)

// errWindowLoad is the failure of a source that cannot be reached.
var errWindowLoad = errors.New("connection refused")

// Albums records the query and returns no albums.
//
// Parameters:
//   - q: the page.
//
// Returns:
//   - catalog.Page[catalog.Album]: an empty page.
//   - error: nil.
func (b *albumsBrowser) Albums(_ context.Context, q catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	b.queries = append(b.queries, q)

	return catalog.Page[catalog.Album]{Items: nil, Total: 0}, nil
}

// AlbumTracks returns no tracks.
//
// Returns:
//   - []catalog.Track: nil.
//   - error: nil.
func (b *albumsBrowser) AlbumTracks(context.Context, string) ([]catalog.Track, error) {
	return nil, nil
}

// newFakeLineup returns a lineup over the browsers, the first the local files and the others
// servers, all in generation 1.
//
// Parameters:
//   - t: the test, from whose context the generations derive.
//   - browsers: the browsers of the sources, in display order.
//
// Returns:
//   - *fakeLineup: the lineup.
func newFakeLineup(t *testing.T, browsers ...source.Browser) *fakeLineup {
	t.Helper()

	list := make([]source.Connection, 0, len(browsers))
	for i, browser := range browsers {
		key, name := source.LocalKey, "Local"
		if i > 0 {
			key, name = "server:"+strconv.Itoa(i), "server "+strconv.Itoa(i)
		}

		lister, _ := browser.(source.ArtistBrowser)
		list = append(list, source.Connection{
			Browser: browser, Artists: lister, Key: key, Name: name, Status: source.StatusConnected,
		})
	}

	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)

	return &fakeLineup{
		ctx: ctx, cancel: cancel, reports: map[string]error{}, tallies: map[string]int{}, list: list, gen: 1,
	}
}

// Bump starts a new generation.
func (l *fakeLineup) Bump() {
	l.next()
}

// Generation returns the current generation.
//
// Returns:
//   - context.Context: the generation's context.
//   - uint64: the generation.
func (l *fakeLineup) Generation() (context.Context, uint64) {
	return l.ctx, l.gen
}

// Report keeps the outcome of a call made in the current generation. It drops one from another
// generation or one the generation canceled.
//
// Parameters:
//   - gen: the generation the call was made in.
//   - key: the source's key.
//   - err: the call's failure, or nil.
func (l *fakeLineup) Report(gen uint64, key string, err error) {
	if gen != l.gen || errors.Is(err, context.Canceled) {
		return
	}

	l.reports[key] = err
}

// Tallied keeps a source's artist count.
//
// Parameters:
//   - key: the source's key.
//   - total: the artists it lists.
func (l *fakeLineup) Tallied(key string, total int) {
	l.tallies[key] = total
}

// next starts a new generation. The new generation cancels the requests of the one before it.
func (l *fakeLineup) next() {
	l.cancel()
	//nolint:fatcontext // Each generation derives from the test's context, never from the one before it.
	l.ctx, l.cancel = context.WithCancel(context.WithoutCancel(l.ctx))
	l.gen++
}

// Active returns the first source, which is the active one.
//
// Returns:
//   - source.Connection: the source.
//   - bool: whether there is one.
func (l *fakeLineup) Active() (source.Connection, bool) {
	if len(l.list) == 0 {
		return source.Connection{}, false
	}

	return l.list[0], true
}

// Choices returns every source with no count.
//
// Returns:
//   - []sourcelist.Choice: the sources, in order.
func (l *fakeLineup) Choices() []sourcelist.Choice {
	choices := make([]sourcelist.Choice, 0, len(l.list))
	for i := range l.list {
		choices = append(choices, sourcelist.Choice{
			Key: l.list[i].Key, Name: l.list[i].Name, Host: "", Count: 0, Status: l.list[i].Status, Counted: false,
		})
	}

	return choices
}

// openActive opens a test view on its lineup's active source.
//
// Parameters:
//   - s: a test view over a fake lineup of the test's browsers.
//
// Returns:
//   - tea.Cmd: what Open returns.
func openActive(s *State) tea.Cmd {
	return s.Open()
}

// lineupOf returns the fake lineup a test view lists from.
//
// Parameters:
//   - s: a test view over a fake lineup of the test's browsers.
//
// Returns:
//   - *fakeLineup: the lineup.
func lineupOf(s *State) *fakeLineup {
	lineup, _ := s.rt.Lineup.(*fakeLineup)

	return lineup
}

// newArtistsTest returns the Artists view over the browsers.
//
// The first is the local files and the others are servers. The view has not opened yet, and its
// work runs at once under the test's context. A mock controller with no expectations drives it, and
// its albums list in year order. The local files offer an artist's albums in that order by default.
//
// Parameters:
//   - t: the test.
//   - rows: how many list rows each column shows.
//   - browsers: the browsers of the sources, in display order.
//
// Returns:
//   - *State: the view, which shows that many rows in each column.
//   - *viewmocks.MockPlayer: the player mock.
func newArtistsTest(t *testing.T, rows int, browsers ...source.Browser) (*State, *viewmocks.MockPlayer) {
	t.Helper()

	ctrl := viewmocks.NewMockPlayer(t)
	ctx := t.Context()

	s := New(&view.Runtime{
		Player:    ctrl,
		Lineup:    newFakeLineup(t, browsers...),
		Favorites: nil,
		Call: func(fn func(ctx context.Context) error) tea.Cmd {
			return func() tea.Msg {
				err := fn(ctx)
				if err != nil {
					return failMsg{err: err}
				}

				return nil
			}
		},
		Load: func(
			key string, gen uint64, items func(ctx context.Context) ([]queue.Item, error),
			act func(ctx context.Context, items []queue.Item) error,
		) tea.Cmd {
			return func() tea.Msg {
				loaded, err := items(ctx)
				if err != nil {
					return loadedMsg{loadErr: err, playErr: nil, key: key, gen: gen}
				}

				return loadedMsg{loadErr: nil, playErr: act(ctx, loaded), key: key, gen: gen}
			}
		},
		State: nil,
		Gone:  nil,
	}, func() catalog.AlbumSort { return catalog.SortYear })
	s.Resize(columnsPanel(rows))

	return s, ctrl
}

// columnsPanel returns a panel whose columns show rows list rows each.
//
// Parameters:
//   - rows: how many rows each column shows.
//
// Returns:
//   - layout.Rect: the panel.
func columnsPanel(rows int) layout.Rect {
	return layout.Rect{Col: 0, Row: 0, Width: 96, Height: rows + style.BorderCells + table.HeaderRows + 1}
}

// artistsBoardState returns the Artists view as the board shows it. The local files are listed,
// with Massive Attack under the artist cursor, and Mezzanine under the album cursor with the Albums
// column in focus.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *State: the view.
//   - *viewmocks.MockPlayer: the player it drives.
//   - *library.ArtistsBrowser: the browser of the local files.
func artistsBoardState(t *testing.T) (*State, *viewmocks.MockPlayer, *library.ArtistsBrowser) {
	t.Helper()

	files := library.ArtistsBoard()
	s, ctrl := newArtistsTest(t, boardRows, files)

	settleArtists(t, s, openActive(s))

	for range library.ArtistsArtistRow {
		pressArtists(t, s, keymap.Down)
	}

	pressArtists(t, s, "right", "j", "j")

	return s, ctrl, files
}

// TestArtistsOpen covers the first open listing the active source's first page of artists. It picks
// the first artist and then its first album, and loads that album's tracks. The artists are counted
// as the source's artists.
func TestArtistsOpen(t *testing.T) {
	t.Parallel()

	s, _, files := artistsBoardState(t)

	assert.Equal(t, []catalog.ArtistQuery{{Offset: 0, Limit: catalog.DefaultPageSize}}, files.ArtistQueries)

	length, more := s.artists.Length()
	assert.Equal(t, library.ArtistsCount, length)
	assert.False(t, more)
	assert.Equal(t, "artist-14", s.artist.ref)
	assert.Equal(t, "album-2", s.album.ref)
	assert.Len(t, s.tracks, 11)
	assert.True(t, s.tracksDone)
	assert.Equal(t, paneAlbums, s.focus)
	assert.Equal(t, []string{"Artists", "Massive Attack"}, s.Crumbs())

	require.Contains(t, lineupOf(s).reports, source.LocalKey)
	require.NoError(t, lineupOf(s).reports[source.LocalKey], "the source is connected")
	assert.Equal(t, map[string]int{source.LocalKey: library.ArtistsCount}, lineupOf(s).tallies,
		"the count is the source's artist count")
}

// TestArtistsTab covers the Artists tab, which finds artists and counts each source's artists in
// the sidebar. A new generation lists the active source again.
func TestArtistsTab(t *testing.T) {
	t.Parallel()

	assert.Equal(t, view.Tab{
		Title: title, Icon: style.IconArtists, Find: catalog.KindArtists, Count: sourcelist.CountArtists,
		Number: view.TabArtists, Finds: true, Browses: true,
	}, Tab())
}

// TestArtistsReopen covers opening the view again, which keeps its listing in the same generation.
// After a refresh it drops the listing, with the focus and cursors back at the start.
func TestArtistsReopen(t *testing.T) {
	t.Parallel()

	s, _, files := artistsBoardState(t)

	assert.Nil(t, openActive(s), "the listing is whole")
	assert.Equal(t, library.ArtistsArtistRow, s.artists.Cursor())

	lineupOf(s).next()
	settleArtists(t, s, openActive(s))

	assert.Equal(t, 0, s.artists.Cursor())
	assert.Equal(t, paneArtists, s.focus)
	assert.Equal(t, "artist-0", s.artist.ref)
	assert.Len(t, files.ArtistQueries, 2)
}

// TestArtistsUnlisted covers a source that cannot list its artists. The view requests nothing
// from it and marks the source as unlisted.
func TestArtistsUnlisted(t *testing.T) {
	t.Parallel()

	files := &albumsBrowser{queries: nil}
	s, _ := newArtistsTest(t, boardRows, files)

	assert.False(t, s.unlisted(), "nothing is listed before the first open")
	assert.Nil(t, openActive(s))
	assert.True(t, s.unlisted())
	assert.Empty(t, files.queries)
	assert.Equal(t, []string{"Artists"}, s.Crumbs())
}

// TestArtistsNoSource covers the view with no source to list opening on nothing.
func TestArtistsNoSource(t *testing.T) {
	t.Parallel()

	s, _ := newArtistsTest(t, boardRows)

	assert.Nil(t, openActive(s))
	assert.False(t, s.unlisted())
}

// TestArtistsResize covers a taller window asking for the pages the columns may now show, and
// keeping each cursor in view.
func TestArtistsResize(t *testing.T) {
	t.Parallel()

	files := library.ArtistsBoard()
	files.ArtistList = files.ArtistList[:catalog.DefaultPageSize*3]
	files.Total = catalog.TotalUnknown
	s, _ := newArtistsTest(t, 10, files)

	settleArtists(t, s, openActive(s))
	assert.Len(t, files.ArtistQueries, 1)

	s.artists.Point(60)
	offset := s.artists.Visible(10).Offset
	settleArtists(t, s, s.Resize(columnsPanel(80)))

	assert.Len(t, files.ArtistQueries, 2, "the taller column reaches the second page")
	assert.Equal(t, offset, s.artists.Visible(80).Offset, "the cursor stays in view where it was")

	s.Resize(layout.Rect{})
	assert.Equal(t, 60, s.artists.Cursor())
	assert.Equal(t, boardRows, rowsIn(boardHeight), "the board lists artists from row 4 to row 27")
	assert.Equal(t, boardRows, rowsIn(columnsPanel(boardRows).Height))
}

// TestArtistsPick covers a pick ending its requests when the next one replaces it, and a pick of
// nothing asking for nothing.
func TestArtistsPick(t *testing.T) {
	t.Parallel()

	var chosen pick

	chosen.choose(t.Context(), "a")
	first := chosen.ctx

	chosen.choose(t.Context(), "b")
	require.ErrorIs(t, first.Err(), context.Canceled)
	require.NoError(t, chosen.ctx.Err())
	assert.Equal(t, "b", chosen.ref)

	seq := chosen.seq

	chosen.choose(t.Context(), "")
	assert.Empty(t, chosen.ref)
	assert.Equal(t, seq+1, chosen.seq)

	ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
	defer cancel()

	chosen.choose(ctx, "d")
	chosen.drop()
	assert.ErrorIs(t, chosen.ctx.Err(), context.Canceled)
}

// TestArtistsOpenInNewAlbumOrder covers the view opening again after the Albums tab chose another
// order for one artist's albums. The artists stay as they are, and the picked artist's albums list
// again from the top in that order.
func TestArtistsOpenInNewAlbumOrder(t *testing.T) {
	t.Parallel()

	s, _, files := artistsBoardState(t)
	artistRow, artists, albums := s.artists.Cursor(), len(files.ArtistQueries), len(files.AlbumQueries)

	settleArtists(t, s, openActive(s))
	assert.Len(t, files.AlbumQueries, albums, "the same order lists nothing again")

	s.albumOrder = func() catalog.AlbumSort { return catalog.SortName }

	settleArtists(t, s, openActive(s))

	assert.Len(t, files.ArtistQueries, artists, "the artists are not asked for again")
	assert.Equal(t, artistRow, s.artists.Cursor())
	require.Greater(t, len(files.AlbumQueries), albums)
	assert.Equal(t, catalog.AlbumQuery{
		Artist: "artist-14", Offset: 0, Limit: catalog.DefaultPageSize, Sort: catalog.SortName,
	}, files.AlbumQueries[len(files.AlbumQueries)-1])
	assert.Zero(t, s.albums.Cursor(), "the albums list from the top")
}
