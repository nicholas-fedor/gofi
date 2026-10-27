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
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/artists/mocks"
)

// fakeLineup is a source set the Artists view lists from: the first of its sources is active,
// and it keeps the outcome and the artist count each source last reported.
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
	list []Source
	// gen is the current generation.
	gen uint64
}

// loadedMsg is how the test's load reports loading the tracks a key acts on and handing them
// to the controller, as the caller's load does.
type loadedMsg struct {
	// loadErr is why the tracks could not be loaded, or nil.
	loadErr error
	// playErr is why the controller refused them, or nil.
	playErr error
	// key is the key of the source the tracks were asked of.
	key string
	// gen is the generation the key was pressed in.
	gen uint64
}

// failMsg is how the test's call reports a controller call's failure.
type failMsg struct {
	// err is the failure.
	err error
}

// albumsBrowser is a source's browser that lists no artists, and records the album queries it
// is asked.
type albumsBrowser struct {
	// queries records the album queries, in order.
	queries []media.AlbumQuery
}

// The fakes serve the view.
var (
	_ Lineup         = (*fakeLineup)(nil)
	_ source.Browser = (*albumsBrowser)(nil)
)

// errWindowLoad stands in for a source that cannot be reached.
var errWindowLoad = errors.New("connection refused")

// Albums records the query and returns no albums.
//
// Parameters:
//   - ctx: unused.
//   - q: the page, which is recorded.
//
// Returns:
//   - media.Page[media.Album]: an empty page.
//   - error: nil.
func (b *albumsBrowser) Albums(_ context.Context, q media.AlbumQuery) (media.Page[media.Album], error) {
	b.queries = append(b.queries, q)

	return media.Page[media.Album]{Items: nil, Total: 0}, nil
}

// AlbumTracks returns no tracks.
//
// Parameters:
//   - ctx: unused.
//   - album: unused.
//
// Returns:
//   - []media.Track: nil.
//   - error: nil.
func (b *albumsBrowser) AlbumTracks(context.Context, string) ([]media.Track, error) {
	return nil, nil
}

// newFakeLineup returns a source set over the browsers, the first being the local files and the
// others servers, in generation 1.
//
// Parameters:
//   - t: the test, whose context the generations derive from.
//   - browsers: the browsers of the sources, in display order.
//
// Returns:
//   - *fakeLineup: the source set.
func newFakeLineup(t *testing.T, browsers ...source.Browser) *fakeLineup {
	t.Helper()

	list := make([]Source, 0, len(browsers))
	for i, browser := range browsers {
		key, name := source.LocalKey, "Local"
		if i > 0 {
			key, name = "server:"+strconv.Itoa(i), "server "+strconv.Itoa(i)
		}

		lister, _ := browser.(source.ArtistBrowser)
		list = append(list, Source{Browser: browser, Artists: lister, Key: key, Name: name})
	}

	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)

	return &fakeLineup{
		ctx: ctx, cancel: cancel, reports: map[string]error{}, tallies: map[string]int{}, list: list, gen: 1,
	}
}

// Generation returns the current generation.
//
// Returns:
//   - context.Context: the generation's context.
//   - uint64: the generation.
func (l *fakeLineup) Generation() (context.Context, uint64) {
	return l.ctx, l.gen
}

// Report keeps the outcome of a call made in the current generation, as the source set keeps a
// status, and drops one from another generation or one the generation canceled.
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

// next starts a new generation, as a refresh or a source switch does, which cancels the
// requests of the one before it.
func (l *fakeLineup) next() {
	l.cancel()
	//nolint:fatcontext // Each generation derives from the test's context, never from the one before it.
	l.ctx, l.cancel = context.WithCancel(context.WithoutCancel(l.ctx))
	l.gen++
}

// active returns the first source, which is the active one.
//
// Returns:
//   - *Source: the source, or nil when there is none.
func (l *fakeLineup) active() *Source {
	if len(l.list) == 0 {
		return nil
	}

	return &l.list[0]
}

// openActive opens a test view on its source set's active source, as the caller opens it.
//
// Parameters:
//   - s: the view, as newArtistsTest made it.
//
// Returns:
//   - tea.Cmd: what Open returns.
func openActive(s *State) tea.Cmd {
	return s.Open(lineupOf(s).active())
}

// lineupOf returns the fake source set a test view lists from.
//
// Parameters:
//   - s: the view, as newArtistsTest made it.
//
// Returns:
//   - *fakeLineup: the source set.
func lineupOf(s *State) *fakeLineup {
	lineup, _ := s.deps.Lineup.(*fakeLineup)

	return lineup
}

// newArtistsTest returns the Artists view over the browsers, the first being the local files
// and the others servers, before it first opens. Its work runs at once under the test's
// context, a mock controller with no expectations drives it, and its albums list in year order,
// the order the local files offer an artist's albums in by default.
//
// Parameters:
//   - t: the test.
//   - rows: how many list rows each column shows.
//   - browsers: the browsers of the sources, in display order.
//
// Returns:
//   - *State: the view, showing rows rows in each column.
//   - *mocks.MockControls: the controller mock.
func newArtistsTest(t *testing.T, rows int, browsers ...source.Browser) (*State, *mocks.MockControls) {
	t.Helper()

	ctrl := mocks.NewMockControls(t)
	log := zerolog.Nop()
	ctx := t.Context()

	s := New(Deps{
		Lineup: newFakeLineup(t, browsers...),
		Ctrl:   ctrl,
		Order:  func() media.AlbumSort { return media.SortYear },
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
			key string, gen uint64, items func(ctx context.Context) ([]playback.Item, error),
			act func(ctx context.Context, items []playback.Item) error,
		) tea.Cmd {
			return func() tea.Msg {
				loaded, err := items(ctx)
				if err != nil {
					return loadedMsg{loadErr: err, playErr: nil, key: key, gen: gen}
				}

				return loadedMsg{loadErr: nil, playErr: act(ctx, loaded), key: key, gen: gen}
			}
		},
		Log: &log,
	})
	s.Resize(rows)

	return s, ctrl
}

// settleArtists runs cmd and every command the messages it delivers start, feeding the Artists
// view's own messages to s, until no command is left. It unpacks batches, as the program would.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - cmd: the first command, or nil.
//
// Returns:
//   - []tea.Msg: the messages that were not the view's, such as a tracksMsg, in order.
func settleArtists(t *testing.T, s *State, cmd tea.Cmd) []tea.Msg {
	t.Helper()

	queue := []tea.Cmd{cmd}

	var others []tea.Msg

	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case nil:
			// The command delivered nothing.
		case tea.BatchMsg:
			queue = append(queue, msg...)
		default:
			follow, ok := s.Update(msg)
			if !ok {
				others = append(others, msg)
			}

			queue = append(queue, follow)
		}
	}

	return others
}

// pressArtists sends key presses to the view and settles what each starts.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - keys: the key presses, as [tea.KeyPressMsg.String] names them, in order.
//
// Returns:
//   - []tea.Msg: the messages that were not the view's, in order.
func pressArtists(t *testing.T, s *State, keys ...string) []tea.Msg {
	t.Helper()

	others := make([]tea.Msg, 0, len(keys))

	for _, key := range keys {
		cmd, ok := s.Key(key)
		require.True(t, ok, "the view takes %s", key)

		others = append(others, settleArtists(t, s, cmd)...)
	}

	return others
}

// artistsBoardState returns the Artists view as the board shows it: the local files listed, Massive
// Attack under the artist cursor, and Mezzanine under the album cursor with the Albums column in
// focus.
func artistsBoardState(t *testing.T) (*State, *mocks.MockControls, *designtest.ArtistsBrowser) {
	t.Helper()

	files := designtest.ArtistsBoard()
	s, ctrl := newArtistsTest(t, boardRows, files)

	settleArtists(t, s, openActive(s))

	for range designtest.ArtistsArtistRow {
		pressArtists(t, s, keymap.Down)
	}

	pressArtists(t, s, "right", "j", "j")

	return s, ctrl, files
}

// TestArtistsOpen covers the first open listing the active source's first page of artists,
// picking the first artist, then its first album, and loading that album's tracks, with the
// artists counted as the source's artists.
func TestArtistsOpen(t *testing.T) {
	t.Parallel()

	s, _, files := artistsBoardState(t)

	assert.Equal(t, []media.ListQuery{{Offset: 0, Limit: paging.DefaultPageSize}}, files.ArtistQueries)

	length, more := s.artists.Length()
	assert.Equal(t, designtest.ArtistsCount, length)
	assert.False(t, more)
	assert.Equal(t, "artist-14", s.artist.ref)
	assert.Equal(t, "album-2", s.album.ref)
	assert.Len(t, s.tracks, 11)
	assert.True(t, s.tracksDone)
	assert.Equal(t, PaneAlbums, s.focus)
	assert.Equal(t, []string{"Artists", "Massive Attack"}, s.Crumbs())

	require.Contains(t, lineupOf(s).reports, source.LocalKey)
	require.NoError(t, lineupOf(s).reports[source.LocalKey], "the source is connected")
	assert.Equal(t, map[string]int{source.LocalKey: designtest.ArtistsCount}, lineupOf(s).tallies,
		"the count is the source's artist count")
}

// TestArtistsReopen covers opening the view again keeping its listing in the same generation,
// and dropping it, with the focus and cursors back at the start, after a refresh.
func TestArtistsReopen(t *testing.T) {
	t.Parallel()

	s, _, files := artistsBoardState(t)

	assert.Nil(t, openActive(s), "the listing is whole")
	assert.Equal(t, designtest.ArtistsArtistRow, s.artistList.Cursor)

	lineupOf(s).next()
	settleArtists(t, s, openActive(s))

	assert.Equal(t, 0, s.artistList.Cursor)
	assert.Equal(t, PaneArtists, s.focus)
	assert.Equal(t, "artist-0", s.artist.ref)
	assert.Len(t, files.ArtistQueries, 2)
}

// TestArtistsUnlisted covers a source that cannot list its artists: the view asks it for
// nothing and says so.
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

	files := designtest.ArtistsBoard()
	files.ArtistList = files.ArtistList[:paging.DefaultPageSize*3]
	files.Total = media.TotalUnknown
	s, _ := newArtistsTest(t, 10, files)

	settleArtists(t, s, openActive(s))
	assert.Len(t, files.ArtistQueries, 1)

	s.artistList = paging.Position{Cursor: 60, Offset: 60}
	settleArtists(t, s, s.Resize(80))

	assert.Len(t, files.ArtistQueries, 2, "the taller column reaches the second page")
	assert.Equal(t, 60, s.artistList.Offset)

	s.Resize(0)
	assert.Equal(t, 60, s.artistList.Cursor)
	assert.Equal(t, boardRows, Rows(boardRows+1), "the board lists artists from row 4 to row 27")
	assert.Equal(t, compactRows, Rows(compactRows+1))
}

// TestArtistsPick covers a pick ending its requests when the next one replaces it, and a pick
// of nothing asking for nothing.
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
