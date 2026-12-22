// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"context"
	"errors"
	"image/color"
	"os"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"
)

// report is an outcome a lineup was told about.
type report struct {
	// err is the outcome.
	err error
	// key is the source's key.
	key string
	// gen is the generation of the call.
	gen uint64
}

// fakeLineup is a lineup with a generation the test can bump, which records the outcomes and the
// counts it is told about.
type fakeLineup struct {
	// ctx is the generation's context.
	ctx context.Context //nolint:containedctx // The fake hands out the generation's context.
	// tallies records the counts, by source.
	tallies map[string]int
	// reports records the outcomes, in order.
	reports []report
	// list holds the sources, the active one first, or none.
	list []source.Connection
	// gen is the current generation.
	gen uint64
}

// failedMsg is what the tests' caller delivers for a player call that failed.
type failedMsg struct {
	// err is the failure.
	err error
}

// noMarks marks no row as a favorite.
type noMarks struct{}

// noCovers has loaded no cover.
type noCovers struct{}

// loadedMsg is what the test's load delivers, which is how loading the items went and the act's
// outcome.
type loadedMsg struct {
	// err is why the items could not be loaded, or nil.
	err error
	// actErr is the act's failure, or nil.
	actErr error
	// key is the key of the source the load reports for.
	key string
	// gen is the generation it reports for.
	gen uint64
}

// Main panels of the design boards, border included.
const (
	// compactWidth is the width of the compact layout's main panel at 80x24.
	compactWidth = 80
	// compactHeight is the height of the compact layout's main panel at 80x24.
	compactHeight = 17
	// fullWidth is the width of the full layout's main panel at 120x36.
	fullWidth = 96
	// fullHeight is the height of the full layout's main panel at 120x36.
	fullHeight = 29
	// compactRows is how many rows the list shows in the compact layout's main panel.
	compactRows = 13
	// fullRows is how many rows the list shows in the full layout's main panel.
	fullRows = 25
)

// errRefused is the failure the tests give a source.
var errRefused = errors.New("refused")

// The fakes serve the view.
var (
	_ view.Catalog = (*fakeLineup)(nil)
	_ view.Marks   = noMarks{}
	_ view.Covers  = noCovers{}
)

// TestMain points the home and XDG directories at a temporary directory, since the TUI the external
// tests run opens a session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// Active returns the first source, which is the active one.
//
// Returns:
//   - source.Connection: the source.
//   - bool: false when there is none.
func (l *fakeLineup) Active() (source.Connection, bool) {
	if len(l.list) == 0 {
		return source.Connection{}, false
	}

	return l.list[0], true
}

// Bump starts a new generation.
func (l *fakeLineup) Bump() {
	l.gen++
}

// Choices returns every source with no count.
//
// Returns:
//   - []sourcelist.Choice: the sources.
func (l *fakeLineup) Choices() []sourcelist.Choice {
	choices := make([]sourcelist.Choice, 0, len(l.list))
	for i := range l.list {
		choices = append(choices, sourcelist.Choice{
			Key: l.list[i].Key, Name: l.list[i].Name, Host: "", Count: 0, Status: l.list[i].Status, Counted: false,
		})
	}

	return choices
}

// Generation returns the current generation.
//
// Returns:
//   - context.Context: the generation's context.
//   - uint64: its number.
func (l *fakeLineup) Generation() (context.Context, uint64) {
	return l.ctx, l.gen
}

// Report records an outcome.
//
// Parameters:
//   - gen: the generation it belongs to.
//   - key: the source's key.
//   - err: the failure, or nil.
func (l *fakeLineup) Report(gen uint64, key string, err error) {
	l.reports = append(l.reports, report{err: err, key: key, gen: gen})
}

// Tallied records a count.
//
// Parameters:
//   - key: the source's key.
//   - total: the count.
func (l *fakeLineup) Tallied(key string, total int) {
	l.tallies[key] = total
}

// Cover returns no cover, which makes the placeholder show.
//
// Returns:
//   - *artwork.Tile: always nil.
func (noCovers) Cover(string, string, artwork.TileSize, color.Color) *artwork.Tile { return nil }

// Album reports that no album is a favorite.
//
// Returns:
//   - bool: always false.
func (noMarks) Album(*catalog.Album) bool { return false }

// Artist reports that no artist is a favorite.
//
// Returns:
//   - bool: always false.
func (noMarks) Artist(*catalog.Artist) bool { return false }

// Queued reports that no queue entry is a favorite.
//
// Returns:
//   - bool: always false.
func (noMarks) Queued(*queue.Item) bool { return false }

// Track reports that no track is a favorite.
//
// Returns:
//   - bool: always false.
func (noMarks) Track(*catalog.Track) bool { return false }

// localSorts returns the orders the local files list albums in.
//
// Returns:
//   - []catalog.AlbumSort: the orders.
func localSorts() []catalog.AlbumSort {
	return []catalog.AlbumSort{catalog.SortAdded, catalog.SortName, catalog.SortArtist, catalog.SortYear}
}

// serverSorts returns the orders a server lists albums in.
//
// Returns:
//   - []catalog.AlbumSort: the orders.
func serverSorts() []catalog.AlbumSort {
	return []catalog.AlbumSort{
		catalog.SortAdded, catalog.SortName, catalog.SortArtist, catalog.SortYear, catalog.SortPlays, catalog.SortRandom,
	}
}

// newState returns the Albums view of the local files in the full layout's main panel.
//
// The local files come from the first browser and offer the local orders. The favorites toggle is
// offered and lists the favorites of the second browser. The view shows the source but has loaded
// nothing.
//
// Parameters:
//   - t: the test.
//   - files: the browser of the local files.
//   - favs: the browser of the favorites, or nil.
//
// Returns:
//   - *State: the view.
//   - *fakeLineup: the lineup it lists under.
func newState(t *testing.T, files, favs *library.AlbumsBrowser) (*State, *fakeLineup) {
	t.Helper()

	src := source.Connection{
		Browser: files, Key: source.LocalKey, Name: "Local", Sorts: localSorts(), Status: source.StatusConnected,
	}
	lineup := &fakeLineup{ctx: t.Context(), tallies: map[string]int{}, reports: nil, list: []source.Connection{src}, gen: 1}

	var liked view.FavoriteLister
	if favs != nil {
		liked = favs
	}

	s := New(&view.Runtime{
		Player: viewmocks.NewMockPlayer(t), Lineup: lineup, Favorites: liked, Articles: catalog.DefaultArticles,
		Call: testCall(t), Load: testLoad,
		Run: designtest.Run(t), State: nil, Gone: nil, Now: library.BoardNow,
	})

	// The panel is measured before the source shows, which drops what the measure asked for.
	s.Resize(panel(fullWidth, fullHeight))
	s.Show()

	return s, lineup
}

// boardState returns the Albums view of the full layout boards, with the local files' albums loaded
// around the cursor and Moon Safari, the third album, under it.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *State: the view.
//   - *fakeLineup: the lineup it lists under.
func boardState(t *testing.T) (*State, *fakeLineup) {
	t.Helper()

	files := &library.AlbumsBrowser{Listing: library.BoardAlbums(), Total: library.AlbumsCount}
	s, lineup := newState(t, files, files)

	settle(t, s, s.load())
	s.albums.Point(library.AlbumsCursor)

	return s, lineup
}

// panel returns a panel of a width and a height at the origin.
//
// Parameters:
//   - width: the width in cells.
//   - height: the height in cells.
//
// Returns:
//   - layout.Rect: the panel.
func panel(width, height int) layout.Rect {
	return layout.Rect{Col: 0, Row: 0, Width: width, Height: height}
}

// lineupOf returns the fake lineup a test view lists under.
//
// Parameters:
//   - s: the view.
//
// Returns:
//   - *fakeLineup: the lineup.
func lineupOf(s *State) *fakeLineup {
	lineup, _ := s.rt.Lineup.(*fakeLineup)

	return lineup
}

// testCall returns a caller that runs each player call at once under the test's context, and
// delivers its failure as a failedMsg.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - func(func(context.Context) error) tea.Cmd: the caller.
func testCall(t *testing.T) func(fn func(ctx context.Context) error) tea.Cmd {
	t.Helper()

	return func(fn func(ctx context.Context) error) tea.Cmd {
		return func() tea.Msg {
			err := fn(t.Context())
			if err != nil {
				return failedMsg{err: err}
			}

			return nil
		}
	}
}

// testLoad loads the items and acts on them at once, and delivers how both went as a loadedMsg.
//
// Parameters:
//   - key: the key of the source the items belong to.
//   - gen: the generation the load belongs to.
//   - items: loads the items.
//   - act: acts on the items.
//
// Returns:
//   - tea.Cmd: loads the items and acts on them.
func testLoad(
	key string, gen uint64, items func(ctx context.Context) ([]queue.Item, error),
	act func(ctx context.Context, items []queue.Item) error,
) tea.Cmd {
	return func() tea.Msg {
		loaded, err := items(context.Background())
		if err != nil {
			return loadedMsg{err: err, actErr: nil, key: key, gen: gen}
		}

		return loadedMsg{err: nil, actErr: act(context.Background(), loaded), key: key, gen: gen}
	}
}

// settle runs a command and every command it leads to, and gives each message to the view. The view
// takes in the pages it requested.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - cmd: the first command, or nil.
//
// Returns:
//   - []tea.Msg: the messages the view did not take.
func settle(t *testing.T, s *State, cmd tea.Cmd) []tea.Msg {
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

// TestNew covers a new view listing nothing, in the session's default orders. It has one card in
// view until the panel is measured.
func TestNew(t *testing.T) {
	t.Parallel()

	lineup := &fakeLineup{ctx: t.Context(), tallies: map[string]int{}, reports: nil, list: nil, gen: 1}
	s := New(&view.Runtime{
		Player: nil, Lineup: lineup, Favorites: nil, Call: nil, Load: nil, State: nil, Gone: nil, Now: nil,
	})

	assert.Empty(t, s.source)
	assert.Equal(t, listedArtist{Ref: "", Name: ""}, s.artist)
	s.order.offer(localSorts(), nil)
	assert.Equal(t, catalog.SortYear, s.order.artist.InUse())
	assert.Equal(t, catalog.SortAdded, s.order.all.InUse())
	assert.Equal(t, 1, s.grid.Visible())
	assert.Nil(t, s.load(), "there is no source to list")
}

// TestTab covers the Albums tab, which finds albums and counts each source's albums in the sidebar.
// It leaves a new generation to the listing it starts.
func TestTab(t *testing.T) {
	t.Parallel()

	assert.Equal(t, view.Tab{
		Title: title, Icon: style.IconAlbums, Find: catalog.KindAlbums, Count: sourcelist.CountAlbums,
		Number: view.TabAlbums, Finds: true, Browses: false,
	}, Tab())
}

// TestShow covers listing the active source from the top:
//   - its name and its orders.
//   - an empty listing with the cursor at the top and without an album to go back to.
//   - no source that names none and offers recently added alone.
func TestShow(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)
	s.rescan()
	s.albums.Point(9)

	s.Show()

	assert.Equal(t, "Local", s.source)
	assert.Equal(t, localSorts(), s.order.all.Menu())
	assert.Equal(t, paging.Position{Cursor: 0, Offset: 0, Free: false}, s.albums.Visible(compactRows))
	assert.False(t, s.albums.Holding())

	length, more := s.albums.Length()
	assert.Zero(t, length)
	assert.True(t, more)

	lineupOf(s).list = nil
	s.Show()

	assert.Empty(t, s.source)
	assert.Equal(t, []catalog.AlbumSort{catalog.SortAdded}, s.order.all.Menu())
}

// TestRescan covers listing the local files again with the cursor kept. The list keeps the album
// under the cursor and moves the cursor back to it once its row loads. With the cursor on no
// loaded album, the list keeps none.
func TestRescan(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)

	s.rescan()

	assert.True(t, s.albums.Holding())
	assert.Equal(t, library.AlbumsCursor, s.albums.Cursor(), "the cursor stays")

	length, _ := s.albums.Length()
	assert.Zero(t, length, "the listing is dropped")

	s.rescan()
	assert.False(t, s.albums.Holding(), "no album is under the cursor")
}

// TestResize covers a resize keeping the cursor in view of the rows that show and fitting the
// grid to the panel.
func TestResize(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)
	s.albums.Point(40)

	s.Resize(panel(compactWidth, compactHeight))

	assert.Equal(t, 40-compactRows+1, s.albums.Visible(compactRows).Offset)

	assert.Equal(t, 4, s.grid.Visible(), "the grid fits one row of four cards in the compact panel")

	require.True(t, s.grid.Key(keymap.ViewToggle, s.albums))
	require.True(t, s.grid.Key(keymap.Down, s.albums))
	assert.Equal(t, 44, s.albums.Cursor(), "down moves the cursor by the four cards across")
	require.True(t, s.grid.Key(keymap.ViewToggle, s.albums))
}

// TestFilter covers the artist filter, which the breadcrumb and the next listing read.
func TestFilter(t *testing.T) {
	t.Parallel()

	s, _ := newState(t, &library.AlbumsBrowser{}, nil)
	artist := listedArtist{Ref: library.AlbumsArtist, Name: library.AlbumsArtist}

	s.filter(artist)
	assert.Equal(t, artist, s.artist)

	require.False(t, s.favoritesOffered(), "gofi keeps no favorites")
}

// TestOrders covers the order a listing uses:
//   - the chosen order where the source offers it, and recently added where it does not.
//   - recently added alone for a source that offers no orders.
//   - a copy of the orders offered.
//
// The artist order the Artists view lists in is the one the view uses for an artist's albums.
func TestOrders(t *testing.T) {
	t.Parallel()

	added := []catalog.AlbumSort{catalog.SortAdded}
	every, one := listedArtist{Ref: "", Name: ""}, listedArtist{Ref: "ar-1", Name: library.AlbumsArtist}

	// tests lists the orders offered and chosen, with the orders the menu lists and uses.
	tests := []struct {
		name                  string
		offered, want         []catalog.AlbumSort
		all, artist           catalog.AlbumSort
		wantAll, wantArtist   catalog.AlbumSort
		samplesAll, sampleArt bool
	}{
		{
			name: "defaults", offered: localSorts(), want: localSorts(), all: catalog.SortAdded,
			artist: catalog.SortYear, wantAll: catalog.SortAdded, wantArtist: catalog.SortYear,
		},
		{
			name: "offered", offered: serverSorts(), want: serverSorts(), all: catalog.SortRandom,
			artist: catalog.SortPlays, wantAll: catalog.SortRandom, wantArtist: catalog.SortPlays, samplesAll: true,
		},
		{
			name: "not offered", offered: localSorts(), want: localSorts(), all: catalog.SortRandom,
			artist: catalog.SortPlays, wantAll: catalog.SortAdded, wantArtist: catalog.SortAdded,
		},
		{
			name: "none named", offered: nil, want: added, all: catalog.SortName, artist: catalog.SortYear,
			wantAll: catalog.SortAdded, wantArtist: catalog.SortAdded,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			o := newOrder()
			o.all.Set(tt.all)
			o.artist.Set(tt.artist)
			o.offer(tt.offered, nil)

			assert.Equal(t, tt.want, o.all.Menu())
			assert.Equal(t, tt.want, o.artist.Menu())
			assert.Equal(t, tt.wantAll, o.inUse(every))
			assert.Equal(t, tt.wantArtist, o.inUse(one))
			assert.Equal(t, tt.samplesAll, o.inUse(every) == catalog.SortRandom)
			assert.Equal(t, tt.sampleArt, o.inUse(one) == catalog.SortRandom)

			if len(tt.offered) > 0 {
				tt.offered[0] = catalog.SortRandom
				assert.Equal(t, catalog.SortAdded, o.all.Menu()[0], "the orders are a copy")
			}
		})
	}
}

// TestFavoritesOnlyOrder covers Favorites only listing every album of a source alone, while gofi
// keeps favorites.
func TestFavoritesOnlyOrder(t *testing.T) {
	t.Parallel()

	o := newOrder()
	o.favorites = true

	assert.True(t, o.favoritesOnly(listedArtist{Ref: "", Name: ""}, true))
	assert.False(t, o.favoritesOnly(listedArtist{Ref: "", Name: ""}, false), "gofi keeps no favorites")
	assert.False(t, o.favoritesOnly(listedArtist{Ref: "ar-1", Name: "Air"}, true), "one artist's albums list in an order alone")
	o.offer(localSorts(), nil)
	assert.Equal(t, catalog.SortYear, o.inUse(listedArtist{Ref: "ar-1", Name: "Air"}))
}
