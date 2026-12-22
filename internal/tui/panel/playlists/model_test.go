// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"errors"
	"image/color"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/warm"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"
)

// report is an outcome a lineup was told about.
type report struct {
	// err is the outcome.
	err error
	// key is the source's key.
	key string
	// gen is the generation the outcome was reported in.
	gen uint64
}

// fakeLineup is a lineup whose generation the test sets. It records the outcomes, the counts, and
// the refreshes it is told about.
type fakeLineup struct {
	// ctx is the generation's context.
	ctx context.Context //nolint:containedctx // The fake hands out the generation's context.
	// tallies records the counts of playlists, by source.
	tallies map[string]int
	// reports records the outcomes, in order.
	reports []report
	// refreshed records the keys of the sources refreshed, in order.
	refreshed []string
	// gen is the lineup's current generation.
	gen uint64
}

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

// calledMsg is what the test's call delivers when the controller call fails.
type calledMsg struct {
	// err is the call's failure.
	err error
}

// favoriteRefs marks the tracks whose Refs it holds as favorites.
type favoriteRefs map[string]bool

// rig is the Playlists view with the lineup, the controller, and the sources it lists from.
type rig struct {
	// s is the view.
	s *State
	// lineup is the lineup the view reports to.
	lineup *fakeLineup
	// ctrl is the player mock.
	ctrl *viewmocks.MockPlayer
	// listed are the sources the view lists, which the view reads at each call.
	listed []listedSource
}

// noCovers has loaded no cover.
type noCovers struct{}

// Main panel of the full layout at 120x36, border included.
const (
	// fullWidth is the width of the full layout's main panel.
	fullWidth = 96
	// fullHeight is the height of the full layout's main panel.
	fullHeight = 29
	// lineupGen is the lineup's generation, apart from the view's own.
	lineupGen = 40
)

// errRefused is the failure the tests give a source or a library.
var errRefused = errors.New("refused")

// The fakes serve the view.
var (
	_ view.Catalog = (*fakeLineup)(nil)
	_ view.Marks   = favoriteRefs{}
)

// The fake serves the view's frame.
var _ view.Covers = noCovers{}

// TestMain points the home and XDG directories at a temporary directory, since the package's
// external tests open a session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// Active returns no source, since the Playlists view lists its own.
//
// Returns:
//   - source.Connection: always the zero Connection.
//   - bool: always false.
func (*fakeLineup) Active() (source.Connection, bool) {
	return source.Connection{}, false
}

// Bump starts a new generation.
func (l *fakeLineup) Bump() {
	l.gen++
}

// Choices returns no source, since the Playlists view offers its own.
//
// Returns:
//   - []sourcelist.Choice: always nil.
func (*fakeLineup) Choices() []sourcelist.Choice {
	return nil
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

// Album reports whether the album's Ref is marked.
//
// Parameters:
//   - album: the album.
//
// Returns:
//   - bool: whether it is.
func (f favoriteRefs) Album(album *catalog.Album) bool {
	return f[album.Ref]
}

// Artist reports that no artist is marked.
//
// Returns:
//   - bool: always false.
func (favoriteRefs) Artist(*catalog.Artist) bool {
	return false
}

// Queued reports whether the item's Ref is marked.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - bool: whether it is.
func (f favoriteRefs) Queued(item *queue.Item) bool {
	return f[item.Ref]
}

// Track reports whether the track's Ref is marked.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - bool: whether it is.
func (f favoriteRefs) Track(track *catalog.Track) bool {
	return f[track.Ref]
}

// Cover returns no cover, and the placeholder shows in its place.
//
// Returns:
//   - *artwork.Tile: always nil.
func (noCovers) Cover(string, string, artwork.TileSize, color.Color) *artwork.Tile { return nil }

// open opens the view on its first source and delivers the pages it requests.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - []tea.Msg: the messages the view did not take.
func (r *rig) open(t *testing.T) []tea.Msg {
	t.Helper()

	return settle(t, r.s, r.s.Open())
}

// openAt puts the list's cursor on a row, opens its detail with enter, and delivers the detail's
// tracks.
//
// Parameters:
//   - t: the test.
//   - row: the row, from 0.
func (r *rig) openAt(t *testing.T, row int) {
	t.Helper()

	r.s.playlists.Point(row)

	cmd, ok := r.s.Key(keymap.Enter, "")
	require.True(t, ok)
	settle(t, r.s, cmd)
	require.True(t, r.s.detailed())
	require.True(t, r.s.loaded())
}

// listedSources lists the sources a test lists.
type listedSources func() []listedSource

// PlaylistSources returns the sources as connections, in the listed order.
//
// Returns:
//   - []source.Connection: the sources.
func (f listedSources) PlaylistSources() []source.Connection {
	listed := f()
	conns := make([]source.Connection, 0, len(listed))

	for i := range listed {
		conns = append(conns, source.Connection{
			Lists: listed[i].Lists, Editor: listed[i].Editor, Warm: listed[i].Warm, Refresh: listed[i].Refresh,
			Key:  listed[i].Key,
			Name: listed[i].Name, Status: listed[i].Status, PlaylistSorts: listed[i].Sorts,
		})
	}

	return conns
}

// PlaylistTotal returns the count of the source with key, as listed.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - int: the count.
//   - bool: whether it is counted.
func (f listedSources) PlaylistTotal(key string) (int, bool) {
	for _, src := range f() {
		if src.Key == key {
			return src.Count, src.Counted
		}
	}

	return 0, false
}

// newRig returns the Playlists view over the sources listed, fitted to the full layout's main panel
// and listing nothing yet.
//
// gofi's own playlists are in lib, or there are none when lib is nil. The built-in lists are those
// of the listed source of gofi's own playlists, if any.
//
// Parameters:
//   - t: the test.
//   - lib: gofi's own playlists, or nil for none.
//   - listed: the sources, in menu order.
//
// Returns:
//   - *rig: the rig.
func newRig(t *testing.T, lib *playliststest.PlaylistLibrary, listed ...listedSource) *rig {
	t.Helper()

	r := &rig{
		lineup: &fakeLineup{ctx: t.Context(), tallies: map[string]int{}, gen: lineupGen},
		ctrl:   viewmocks.NewMockPlayer(t),
		listed: listed,
	}

	// Each source records its refreshes with the lineup.
	for i := range r.listed {
		key := r.listed[i].Key
		r.listed[i].Refresh = func() { r.lineup.refreshed = append(r.lineup.refreshed, key) }
	}

	deps := Deps{
		Sources: listedSources(func() []listedSource { return r.listed }), Load: testLoad(t), SourceName: sourceName,
		Kinds: &accounts.Accounts{},
	}

	if lib != nil {
		deps.Library = lib
	}

	for i := range listed {
		if lister, ok := listed[i].Lists.(*playliststest.PlaylistLister); ok && listed[i].Key == source.PlaylistsKey {
			deps.Builtins = lister
		}
	}

	r.s = New(&view.Runtime{
		Ctx: t.Context(), Run: designtest.Run(t), Player: r.ctrl, Lineup: r.lineup, Favorites: nil, Call: testCall(t), Load: nil, State: nil, Gone: nil,
		Now: playliststest.RecentNow,
	}, deps)
	r.s.Resize(layout.Rect{Col: 0, Row: 0, Width: fullWidth, Height: fullHeight})

	return r
}

// youtubeLister returns the YouTube board's playlists, each with Liked Music's videos.
//
// Returns:
//   - *playliststest.PlaylistLister: the lister.
func youtubeLister() *playliststest.PlaylistLister {
	return &playliststest.PlaylistLister{Listing: playliststest.YouTubePlaylistRows(), Tracks: playliststest.LikedTracks()}
}

// youtubeSource returns the YouTube source of the boards, which lists playlists through lister.
//
// Parameters:
//   - lister: the lister.
//
// Returns:
//   - listedSource: the source.
func youtubeSource(lister *playliststest.PlaylistLister) listedSource {
	return listedSource{Lists: lister, Key: accounts.YouTubeKey, Name: "YouTube"}
}

// serverSource returns the Navidrome server of the boards, which lists playlists through lister.
//
// Parameters:
//   - lister: the lister.
//
// Returns:
//   - listedSource: the source.
func serverSource(lister *playliststest.PlaylistLister) listedSource {
	return listedSource{Lists: lister, Key: designtest.ServerKey, Name: "Navidrome"}
}

// ownLister returns gofi's own lists as the gofi boards list them, with the boards' favorites and
// plays.
//
// Returns:
//   - *playliststest.PlaylistLister: the lister.
func ownLister() *playliststest.PlaylistLister {
	return &playliststest.PlaylistLister{
		Listing: playliststest.OwnPlaylistRows(), Favs: playliststest.BoardFavorites(), Plays: playliststest.BoardPlays(),
	}
}

// ownLibrary returns gofi's own playlists, of which Late Night holds its boards' entries.
//
// Returns:
//   - *playliststest.PlaylistLibrary: the playlists.
func ownLibrary() *playliststest.PlaylistLibrary {
	return &playliststest.PlaylistLibrary{
		Rows: map[int64][]playlists.Entry{playliststest.LateNightID: playliststest.LateNightEntries()},
	}
}

// ownSource returns the source of gofi's own lists, which lists them through lister.
//
// Parameters:
//   - lister: the lister.
//
// Returns:
//   - listedSource: the source.
func ownSource(lister *playliststest.PlaylistLister) listedSource {
	return listedSource{Lists: lister, Key: source.PlaylistsKey, Name: "gofi"}
}

// ownRig returns the view open on gofi's own lists, with Late Night's entries in its library.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig: the rig.
//   - *playliststest.PlaylistLister: the lister of gofi's own lists.
//   - *playliststest.PlaylistLibrary: gofi's own playlists.
func ownRig(t *testing.T) (*rig, *playliststest.PlaylistLister, *playliststest.PlaylistLibrary) {
	t.Helper()

	lister, lib := ownLister(), ownLibrary()
	r := newRig(t, lib, ownSource(lister))
	r.open(t)

	return r, lister, lib
}

// sourceName names a source as the sidebar lists it.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - string: its name.
func sourceName(key string) string {
	switch kind, _, _ := strings.Cut(key, ":"); kind {
	case source.LocalKey:
		return "Local"
	case source.RadioKey:
		return "Internet radio"
	case "youtube":
		return "YouTube"
	case "subsonic":
		return "Navidrome"
	default:
		return kind
	}
}

// testCall runs a controller call at once under the test's context, delivering a calledMsg when the
// call fails.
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
				return calledMsg{err: err}
			}

			return nil
		}
	}
}

// testLoad loads the items and acts on them at once under the test's context, delivering how both
// went as a loadedMsg.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - func(string, uint64, func(context.Context) ([]queue.Item, error), func(context.Context,
//     []queue.Item) error) tea.Cmd: the loader.
func testLoad(t *testing.T) func(
	key string, gen uint64, items func(ctx context.Context) ([]queue.Item, error),
	act func(ctx context.Context, items []queue.Item) error,
) tea.Cmd {
	t.Helper()

	return func(
		key string, gen uint64, items func(ctx context.Context) ([]queue.Item, error),
		act func(ctx context.Context, items []queue.Item) error,
	) tea.Cmd {
		return func() tea.Msg {
			loaded, err := items(t.Context())
			if err != nil {
				return loadedMsg{err: err, actErr: nil, key: key, gen: gen}
			}

			return loadedMsg{err: nil, actErr: act(t.Context(), loaded), key: key, gen: gen}
		}
	}
}

// settle runs a command and every command it leads to, and passes each message to the view. The
// view then has the pages and the tracks it requested.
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

// TestNew covers a new view listing no source, in its first generation, with nothing to load.
func TestNew(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil)
	ctx, gen := r.s.generation()

	assert.Empty(t, r.s.SourceKey())
	assert.Empty(t, r.s.source)
	assert.Equal(t, uint64(1), gen)
	require.NoError(t, ctx.Err())
	assert.False(t, r.s.detailed())
	assert.Nil(t, r.s.load(), "there is no source to list")
	assert.Nil(t, r.s.Open(), "there is no source to open on")
}

// TestTab covers the Playlists tab, which finds playlists and counts each source's playlists in the
// sidebar.
func TestTab(t *testing.T) {
	t.Parallel()

	assert.Equal(t, view.Tab{
		Title: title, Icon: style.IconPlaylists, Find: catalog.KindPlaylists, Count: sourcelist.CountPlaylists,
		Number: view.TabPlaylists, Finds: true, Browses: false,
	}, Tab())
}

// TestHelp covers the keys the help overlay names for the view, which follow what it shows:
//   - gofi's own lists take the keys that keep the user's playlists.
//   - one of the user's playlists takes the keys that edit it.
//   - Favorites takes x, and Recently played takes none.
//   - another source's playlists, and a detail of one, take none.
func TestHelp(t *testing.T) {
	t.Parallel()

	none := keymap.Group{Title: "", Entries: nil}

	r, _, _ := ownRig(t)
	assert.Equal(t, keymap.Group{Title: "PLAYLISTS", Entries: []keymap.Entry{
		{Caps: "n", Text: "new playlist", Keys: []string{keymap.New}},
		{Caps: "e", Text: "rename", Keys: []string{keymap.Edit}},
		{Caps: "x", Text: "delete", Keys: []string{keymap.Remove}},
	}}, r.s.Help(), "gofi's own lists")

	r.openAt(t, playliststest.OwnCursor)
	assert.Equal(t, keymap.Group{Title: "PLAYLIST", Entries: []keymap.Entry{
		{Caps: "K J", Text: "move", Keys: []string{keymap.MoveUp, keymap.MoveDown, keymap.MoveUpShift, keymap.MoveDownShift}},
		{Caps: "x", Text: "remove", Keys: []string{keymap.Remove}},
		{Caps: "e", Text: "rename", Keys: []string{keymap.Edit}},
		{Caps: "X", Text: "delete", Keys: []string{keymap.DeletePlaylist, keymap.DeletePlaylistShift}},
	}}, r.s.Help(), "one of the user's playlists")

	favorites, _, _ := ownRig(t)
	favorites.openAt(t, 0)
	assert.Equal(t, keymap.Group{Title: "FAVORITES", Entries: []keymap.Entry{
		{Caps: "x", Text: "remove", Keys: []string{keymap.Remove}},
	}}, favorites.s.Help(), "Favorites")

	plays, _, _ := ownRig(t)
	plays.openAt(t, 1)
	assert.Equal(t, none, plays.s.Help(), "Recently played")

	other := newRig(t, ownLibrary(), youtubeSource(youtubeLister()))
	other.open(t)
	assert.Equal(t, none, other.s.Help(), "another source's playlists")

	other.openAt(t, 0)
	assert.Equal(t, none, other.s.Help(), "another source's playlist")
}

// TestWarms covers what the warms follow in the Playlists view:
//   - nothing while the listing shows.
//   - the row under the detail's cursor, the playlist the detail shows, its first track, and that
//     its tracks loaded, once they have.
func TestWarms(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)

	assert.Equal(t, warm.Shown{}, r.s.Warms(), "the listing warms nothing")

	r.openAt(t, 1)
	pointDetail(t, r, 2)

	opened, _ := r.s.opened()
	tracks := playliststest.LikedTracks()

	assert.Equal(t, warm.Shown{
		Row:    warm.Target{Source: tracks[2].Source, Ref: tracks[2].Ref},
		Opened: warm.Target{Source: opened.Source, Ref: opened.Ref},
		First:  warm.Target{Source: tracks[0].Source, Ref: tracks[0].Ref},
		Loaded: true,
	}, r.s.Warms())
}

// TestShow covers the view's own generation. show lists another source from its first playlist,
// emptying the listing, closing the detail, and starting a generation that cancels the requests of
// the one before it. gofi's own playlists end with the row that creates one.
func TestShow(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)
	r.openAt(t, 0)

	before, gen := r.s.generation()
	r.s.playlists.Point(3)

	r.s.show(&listedSource{Key: designtest.ServerKey, Name: "Navidrome"})

	after, next := r.s.generation()
	length, more := r.s.playlists.Length()

	assert.Equal(t, designtest.ServerKey, r.s.SourceKey())
	assert.Equal(t, "Navidrome", r.s.source)
	assert.Equal(t, paging.Position{Cursor: 0, Offset: 0, Free: false},
		r.s.playlists.Visible(fullHeight-style.BorderCells-table.HeaderRows))
	assert.False(t, r.s.detailed())
	assert.Zero(t, length)
	assert.True(t, more, "the new listing has not loaded")
	assert.False(t, r.s.creates)
	assert.Equal(t, gen+1, next)
	require.ErrorIs(t, before.Err(), context.Canceled)
	require.NoError(t, after.Err())

	r.s.show(&listedSource{Key: source.PlaylistsKey, Name: "gofi"})
	assert.True(t, r.s.creates, "gofi's own playlists end with the row that creates one")
}

// TestNoted covers the outcome of the view's call reported under the lineup's generation, which is
// apart from the view's own.
func TestNoted(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil)

	r.s.noted(accounts.YouTubeKey, errRefused)

	require.Len(t, r.lineup.reports, 1)
	assert.Equal(t, report{err: errRefused, key: accounts.YouTubeKey, gen: lineupGen}, r.lineup.reports[0])
}

// TestSourceOf covers a source found by its key among the sources read now, and none for a key
// no source has.
func TestSourceOf(t *testing.T) {
	t.Parallel()

	lister := youtubeLister()
	r := newRig(t, nil, youtubeSource(lister))

	src, ok := r.s.sourceOf(accounts.YouTubeKey)
	require.True(t, ok)
	assert.Equal(t, "YouTube", src.Name)

	r.listed = nil

	_, ok = r.s.sourceOf(accounts.YouTubeKey)
	assert.False(t, ok, "a source removed since is gone")
}

// twoSourcesRig returns the view open on the Navidrome server, with YouTube after it in its source
// menu.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig: the rig.
func twoSourcesRig(t *testing.T) *rig {
	t.Helper()

	r := newRig(t, nil, serverSource(youtubeLister()), youtubeSource(youtubeLister()))
	r.open(t)

	return r
}

// TestSources covers the source side of the view's pickers.
//
// It offers the sources that keep playlists. Each has its status mark and its count or status word
// as the source menu draws them. It reports which one is listed, and a pick or a step lists another
// in the view alone.
func TestSources(t *testing.T) {
	t.Parallel()

	r := twoSourcesRig(t)
	r.listed[0].Count, r.listed[0].Counted = 1046, true
	r.listed[1].Status, r.listed[1].Count, r.listed[1].Counted = source.StatusOffline, 14, true
	side := sources{state: r.s}

	assert.Equal(t, []menu.SourceEntry{
		{
			Key: designtest.ServerKey, Name: "Navidrome", Mark: "●", MarkTone: theme.TextDim, Label: "1,046",
			LabelTone: theme.TextDim,
		},
		{
			Key: accounts.YouTubeKey, Name: "YouTube", Mark: "×", MarkTone: theme.Error, Label: "offline",
			LabelTone: theme.Error,
		},
	}, side.Choices(), "an offline source shows the status word in place of its count")
	assert.Equal(t, designtest.ServerKey, side.Listed())

	settle(t, r.s, side.Step(1))
	assert.Equal(t, accounts.YouTubeKey, r.s.SourceKey())

	settle(t, r.s, side.Choose(designtest.ServerKey))
	assert.Equal(t, designtest.ServerKey, r.s.SourceKey())
}

// TestSourceMenu covers the view's source menu.
//
// ctrl+s opens it while the listing shows, and enter or a click on an entry lists that source. ] steps
// to the next source. While the detail shows, ctrl+s is left to the TUI. The menu hangs over the
// panel, and an empty panel or the view opening again closes it.
func TestSourceMenu(t *testing.T) {
	t.Parallel()

	r := twoSourcesRig(t)

	_, took := r.s.Key(keymap.SourceMenu, "")
	require.True(t, took)
	require.True(t, r.s.Menu())

	pal := designtest.Palette(t)
	frame := view.Frame{Playback: new(playliststest.YouTubePlayback()), Marks: favoriteRefs{}, Control: nil, Covers: noCovers{}}

	// drawn draws a rig's panel at the board's size.
	drawn := func(shown *rig) *canvas.Canvas {
		cv := canvas.New(fullWidth, fullHeight, pal.Base)
		shown.s.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: fullWidth, Height: fullHeight}, &frame, pal)

		return cv
	}

	assert.Contains(t, drawn(r).Plain(), "YouTube", "the menu lists the sources")

	clicked := twoSourcesRig(t)
	_, _ = clicked.s.Key(keymap.SourceMenu, "")

	entry, marked := designtest.ZoneAt(t, drawn(clicked), "● YouTube")
	require.True(t, marked, "the YouTube entry is a zone")

	cmd, took := clicked.s.Click(entry)
	require.True(t, took)
	settle(t, clicked.s, cmd)
	assert.Equal(t, accounts.YouTubeKey, clicked.s.SourceKey(), "a click on the entry chooses it")

	_, _ = r.s.Key(keymap.Down, "")
	cmd, _ = r.s.Key(keymap.Enter, "")
	settle(t, r.s, cmd)
	assert.Equal(t, accounts.YouTubeKey, r.s.SourceKey())
	assert.False(t, r.s.Menu())

	cmd, took = r.s.Key(keymap.NextSource, "")
	require.True(t, took)
	settle(t, r.s, cmd)
	assert.Equal(t, designtest.ServerKey, r.s.SourceKey())

	_, _ = r.s.Key(keymap.SourceMenu, "")
	assert.Nil(t, r.s.Resize(layout.Rect{}))
	assert.False(t, r.s.Menu())

	_, _ = r.s.Key(keymap.SourceMenu, "")
	r.s.Open()
	assert.False(t, r.s.Menu())

	r.s.Resize(layout.Rect{Col: 0, Row: 0, Width: fullWidth, Height: fullHeight})
	r.openAt(t, 0)

	_, took = r.s.Key(keymap.SourceMenu, "")
	assert.False(t, took, "the detail has no source picker")
}

// TestFocusedRow covers the row the shared keys act on, which is a favorite of Favorites with the
// favorite's kind, and none while the listing shows.
func TestFocusedRow(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, 0)

	row, ok := r.s.Focused()
	require.True(t, ok)
	require.NotNil(t, row.Favorite)
	assert.Equal(t, row.Favorite.Kind, row.Kind)

	r.s.close()

	_, ok = r.s.Focused()
	assert.False(t, ok)
}
