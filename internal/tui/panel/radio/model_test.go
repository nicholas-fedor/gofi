// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// failMsg is the message the test's call turns a failed controller call into.
type failMsg struct {
	// err is the failure.
	err error
}

// fakeLister serves stations from memory, and marks those of its rows that are favorites.
type fakeLister struct {
	// err fails every call when set.
	err error
	// stations are the stations it lists, as the view lists them.
	stations []listedStation
}

// fakePlayer records the play and add commands it receives.
type fakePlayer struct {
	// Player panics on the calls the view never makes.
	view.Player

	// err fails every call when set.
	err error
	// played records the items of each Play call.
	played [][]queue.Item
	// added records the items of each Add call.
	added [][]queue.Item
	// starts records the start of each Play call.
	starts []int
}

// fakeLineup records the failures the view reports.
type fakeLineup struct {
	// Catalog panics on the calls the view never makes.
	view.Catalog

	// ctx is the generation's context.
	ctx context.Context //nolint:containedctx // The generation's context is the test's.
	// keys records the source of each report.
	keys []string
	// errs records the failure of each report.
	errs []error
}

// clock is a clock the tests move by hand.
type clock struct {
	// at is the time the clock reads.
	at time.Time
}

// errRadio is the failure the fakes report.
var errRadio = errors.New("radio fake failed")

// The fakes are the test's controller, stations and favorites.
var (
	_ view.Player      = (*fakePlayer)(nil)
	_ StationLister    = (*fakeLister)(nil)
	_ StationFavorites = (*fakeLister)(nil)
)

// TestMain points the home and XDG directories at a temporary directory, since the tests that run
// the whole TUI open a session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// Stations returns the rows as the stations keep them, or err.
//
// Parameters:
//   - ctx: unused.
//
// Returns:
//   - []stations.Station: the stations.
//   - error: err.
func (f *fakeLister) Stations(context.Context) ([]stations.Station, error) {
	if f.err != nil {
		return nil, f.err
	}

	kept := make([]stations.Station, 0, len(f.stations))

	for i := range f.stations {
		row := &f.stations[i]

		kept = append(kept, stations.Station{
			Added: time.Time{}, Name: row.Name, URL: row.URL, Genre: row.Genre, Codec: row.Codec,
			Country: row.Country, Description: "", Homepage: "", Logo: row.Logo, UUID: "", ID: row.ID,
			Kbps: row.Kbps, Variable: row.Variable,
		})
	}

	return kept, nil
}

// FavoriteStations marks the rows that are favorites.
//
// Parameters:
//   - ctx: unused.
//   - ids: unused, as every favorite row is marked.
//
// Returns:
//   - map[int64]bool: true for the ID of each favorite row.
//   - error: nil.
func (f *fakeLister) FavoriteStations(context.Context, []int64) (map[int64]bool, error) {
	marked := map[int64]bool{}

	for i := range f.stations {
		if f.stations[i].Favorite {
			marked[f.stations[i].ID] = true
		}
	}

	return marked, nil
}

// Generation returns the test's context in generation 1.
//
// Returns:
//   - context.Context: the context.
//   - uint64: 1.
func (f *fakeLineup) Generation() (context.Context, uint64) {
	return f.ctx, 1
}

// Report records a report.
//
// Parameters:
//   - gen: unused.
//   - key: the source, which is recorded.
//   - err: the failure, which is recorded.
func (f *fakeLineup) Report(_ uint64, key string, err error) {
	f.keys = append(f.keys, key)
	f.errs = append(f.errs, err)
}

// Play records the call.
//
// Parameters:
//   - items: the items, which are recorded.
//   - start: the start, which is recorded.
//
// Returns:
//   - error: err.
func (f *fakePlayer) Play(_ context.Context, items []queue.Item, start int) error {
	f.played = append(f.played, items)
	f.starts = append(f.starts, start)

	return f.err
}

// Add records the call.
//
// Parameters:
//   - items: the items, which are recorded.
//
// Returns:
//   - error: err.
func (f *fakePlayer) Add(_ context.Context, items []queue.Item) error {
	f.added = append(f.added, items)

	return f.err
}

// now returns the time the clock reads.
//
// Returns:
//   - time.Time: the time.
func (c *clock) now() time.Time {
	return c.at
}

// boardStations returns the stations the Radio board lists, in the order the user added them,
// with what the board says decodes each.
//
// Returns:
//   - []Station: the stations.
func boardStations() []listedStation {
	stored := radio.BoardStations()
	listed := make([]listedStation, 0, len(stored))

	for i := range stored {
		listed = append(listed, stationRow(&stored[i], radio.Decoder(stored[i].Codec)))
	}

	return listed
}

// newWith returns a Radio view over lister and player that reads the time from now, before it
// loads anything. It tells each row's decoder as the board does, and offers no Browse.
//
// Parameters:
//   - t: the test.
//   - lister: the stations it lists.
//   - player: the controller stand-in.
//   - now: the clock.
//
// Returns:
//   - *State: the view.
func newWith(t *testing.T, lister *fakeLister, player view.Player, now func() time.Time) *State {
	t.Helper()

	return New(runtimeOf(t, player, now, &fakeLineup{Catalog: nil, ctx: t.Context(), keys: nil, errs: nil}), &Deps{
		Stations: lister, Favorites: lister, Decoder: radio.Decoder, Directory: nil, Noter: nil, Adder: nil,
	})
}

// runtimeOf returns the runtime of a Radio view that drives player, reads the time from now and
// reports to lineup. Its calls turn a failure into a failMsg.
//
// Parameters:
//   - t: the test.
//   - player: the controller stand-in.
//   - now: the clock.
//   - lineup: where the view's failures go.
//
// Returns:
//   - *view.Runtime: the runtime.
func runtimeOf(t *testing.T, player view.Player, now func() time.Time, lineup view.Catalog) *view.Runtime {
	t.Helper()

	return &view.Runtime{
		Ctx: t.Context(), Run: designtest.Run(t), Player: player, Lineup: lineup, Favorites: nil,
		Call: func(fn func(ctx context.Context) error) tea.Cmd {
			return func() tea.Msg {
				if err := fn(t.Context()); err != nil {
					return failMsg{err: err}
				}

				return nil
			}
		},
		Load: nil, State: nil, Gone: nil, Now: now,
	}
}

// panelOf returns a Radio panel with rows inside its border.
//
// Parameters:
//   - rows: the rows inside the border.
//
// Returns:
//   - layout.Rect: the panel.
func panelOf(rows int) layout.Rect {
	return layout.Rect{Col: 0, Row: 0, Width: radio.Panel().Width, Height: rows + style.BorderCells}
}

// browsingRadio returns a Radio view over the board's stations with Browse open on the Browse
// board's stations, its first page loaded. Its player records the plays, and its editor the
// stations Browse adds.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *State: the view.
//   - *radio.Directory: the directory Browse asks.
//   - *radio.Stations: the editor.
func browsingRadio(t *testing.T) (*State, *radio.Directory, *radio.Stations) {
	t.Helper()

	return browsingWith(t, radio.BrowseStations())
}

// browsingOver returns the Radio view showing Browse over a directory that lists found.
//
// Parameters:
//   - t: the test.
//   - found: the stations the directory lists.
//
// Returns:
//   - *State: the view.
func browsingOver(t *testing.T, found []directory.Station) *State {
	t.Helper()

	s, _, _ := browsingWith(t, found)

	return s
}

// browsingWith returns the Radio view loaded with the board's stations and showing Browse over a
// directory that lists found, with the directory and the editor.
//
// Parameters:
//   - t: the test.
//   - found: the stations the directory lists.
//
// Returns:
//   - *State: the view.
//   - *radio.Directory: the directory Browse asks.
//   - *radio.Stations: the editor.
func browsingWith(t *testing.T, found []directory.Station) (*State, *radio.Directory, *radio.Stations) {
	t.Helper()

	dir, editor := radio.NewDirectory(found), radio.NewStations()
	lister := &fakeLister{stations: boardStations(), err: nil}
	lineup := &fakeLineup{Catalog: nil, ctx: t.Context(), keys: nil, errs: nil}
	s := New(runtimeOf(t, &fakePlayer{}, time.Now, lineup), &Deps{
		Stations: lister, Favorites: lister, Decoder: radio.Decoder, Directory: dir, Noter: nil,
		Adder: editor,
	})

	s.Resize(radio.Panel())
	loaded(t, s, s.list())

	cmd, ok := s.Key(keymap.Browse, "")
	require.True(t, ok)
	assert.Empty(t, settleView(t, s, cmd))
	require.True(t, s.browse.Showing())

	return s, dir, editor
}

// settleView runs a command and every command the messages it delivers start in the Radio view,
// until none is left. Timers are not run, so a pause in Browse's typing never ends on its own.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - cmd: the command, or nil.
//
// Returns:
//   - []tea.Msg: the messages the view leaves to the TUI, such as its asks.
func settleView(t *testing.T, s *State, cmd tea.Cmd) []tea.Msg {
	t.Helper()

	var left []tea.Msg

	queued := []tea.Cmd{cmd}

	for len(queued) > 0 {
		next := queued[0]
		queued = queued[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case tea.BatchMsg:
			queued = append(queued, msg...)
		case nil:
			// The command delivered nothing.
		default:
			follow, ok := s.Update(msg)
			if !ok {
				left = append(left, msg)

				continue
			}

			queued = append(queued, follow)
		}
	}

	return left
}

// newEmpty returns a Radio view that lists nothing, before it loads.
//
// Parameters:
//   - t: the test.
//   - now: the clock.
//
// Returns:
//   - *State: the view.
func newEmpty(t *testing.T, now func() time.Time) *State {
	t.Helper()

	return newWith(t, &fakeLister{err: nil, stations: nil}, &fakePlayer{}, now)
}

// loaded runs a load of the view and hands it what the load delivers.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - cmd: the load.
func loaded(t *testing.T, s *State, cmd tea.Cmd) {
	t.Helper()

	require.NotNil(t, cmd)

	_, ok := s.Update(cmd())
	require.True(t, ok, "the load delivers the stations")
}

// radioWith returns a Radio view over a controller, sized to a panel and with the board's stations
// loaded.
//
// Parameters:
//   - t: the test.
//   - player: the controller stand-in.
//   - rows: the rows inside the panel.
//
// Returns:
//   - *State: the view.
func radioWith(t *testing.T, player view.Player, rows int) *State {
	t.Helper()

	s := newWith(t, &fakeLister{stations: boardStations(), err: nil}, player, time.Now)

	s.Resize(panelOf(rows))
	loaded(t, s, s.list())

	return s
}

// boardView returns the Radio view the board shows: the stations loaded in the order the stations
// library lists them, NTS Radio 1 under the cursor, and the stream title on air for 0:42.
//
// Parameters:
//   - t: the test.
//   - st: the playback state the view observes.
//
// Returns:
//   - *State: the view.
func boardView(t *testing.T, st *playback.State) *State {
	t.Helper()

	at := &clock{at: radio.Epoch()}
	s := New(runtimeOf(t, &fakePlayer{}, at.now, &fakeLineup{Catalog: nil, ctx: t.Context(), keys: nil, errs: nil}),
		&Deps{Stations: boardLibrary(t), Favorites: nil, Decoder: radio.Decoder, Directory: nil, Noter: nil, Adder: nil})

	s.Resize(radio.Panel())
	loaded(t, s, s.list())
	s.observe(st)

	at.at = at.at.Add(radio.RadioAge)
	s.observe(st)

	for range radio.RadioCursor {
		_, handled := s.Key("down", "")
		require.True(t, handled)
	}

	focused, ok := s.station()
	require.True(t, ok)
	require.Equal(t, "NTS Radio 1", focused.Name, "the board's row of NTS Radio 1")

	return s
}

// boardLibrary returns a stations library over a store of the test's own, which keeps the Radio
// board's stations as the user added them.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *stations.Library: the library.
func boardLibrary(t *testing.T) *stations.Library {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	lib := stations.NewLibrary(db)

	for _, station := range radio.BoardStations() {
		_, err = lib.AddStation(t.Context(), station.Name, station.URL, stations.Details{
			Genre: station.Genre, Country: station.Country, Codec: station.Codec, Homepage: "", Logo: station.Logo,
			UUID: "", Kbps: station.Kbps, Variable: station.Variable,
		})
		require.NoError(t, err)
	}

	return lib
}

// reportingPlayback returns the board's playback state with a stream that says what it plays.
//
// Returns:
//   - playback.State: the state.
func reportingPlayback() playback.State {
	st := radio.Playback()
	st.Stream = audio.Live{
		Name: "SomaFM: Groove Salad", Genre: "Ambient", Description: "Ambient beats & grooves",
		Format:   audio.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 128},
		Variable: false, ICY: true,
	}

	return st
}

// TestListed covers a stored station becoming a row with its details and decoder, not marked as a
// favorite.
func TestListed(t *testing.T) {
	t.Parallel()

	added := radio.Epoch()
	row := stationRow(&stations.Station{
		Added: added, Name: "FIP", URL: "https://fip.example/", Genre: "Jazz", Codec: "AAC", Country: "FR",
		Description: "Eclectic", Homepage: "", UUID: "", ID: 4, Kbps: 192, Variable: true,
	}, ffmpeg.SupportFFmpeg)

	assert.Equal(t, listedStation{
		Name: "FIP", URL: "https://fip.example/", Genre: "Jazz", Codec: "AAC", Country: "FR",
		Kbps: 192, Decoder: ffmpeg.SupportFFmpeg, ID: 4, Variable: true, Favorite: false,
	}, row)
}

// TestTab covers the Radio tab, which has no find and lists no source. The sidebar counts each
// source's albums while it shows.
func TestTab(t *testing.T) {
	t.Parallel()

	assert.Equal(t, view.Tab{
		Title: title, Icon: style.IconRadio, Find: catalog.KindAll, Count: sourcelist.CountAlbums,
		Number: view.TabRadio, Finds: false, Browses: false,
	}, Tab())
}

// TestHelp covers the keys the help overlay names for the view: the keys that add and find
// stations while the stations show, and Browse's own while Browse shows in their place.
func TestHelp(t *testing.T) {
	t.Parallel()

	assert.Equal(t, keymap.Group{Title: "RADIO", Entries: []keymap.Entry{
		{Caps: "n", Text: "add station", Keys: []string{keymap.New}},
		{Caps: "e", Text: "edit", Keys: []string{keymap.Edit}},
		{Caps: "i", Text: "import", Keys: []string{keymap.Import}},
		{Caps: "b", Text: "browse", Keys: []string{keymap.Browse}},
	}}, newEmpty(t, time.Now).Help())

	assert.Equal(t, keymap.Group{Title: "BROWSE", Entries: []keymap.Entry{
		{Caps: "/", Text: "search", Keys: []string{keymap.Search}},
		{Caps: "f", Text: "filter", Keys: []string{keymap.Filter}},
		{Caps: "ctrl+o", Text: "sort", Keys: []string{keymap.SortMenu}},
		{Caps: "a", Text: "add station", Keys: []string{keymap.Add}},
		{Caps: "ctrl+r", Text: "refresh", Keys: []string{keymap.Refresh}},
	}}, browsingOver(t, nil).Help(), "Browse shows")
}

// TestRadioOpen covers the first opening listing the stations and later ones listing nothing,
// and Reload listing them again only once they have loaded.
func TestRadioOpen(t *testing.T) {
	t.Parallel()

	s := newEmpty(t, time.Now)
	assert.Nil(t, s.reload(), "a view that never listed its stations lists them when it opens")

	loaded(t, s, s.Open())
	assert.Nil(t, s.Open(), "the stations have loaded")

	loaded(t, s, s.reload())
}

// TestRadioObserve covers the view noticing a radio station is current, which takes the NOW
// STREAMING block's rows from the list. It also covers dating title changes. A new title or a
// new entry restarts the age, and the same title keeps it.
func TestRadioObserve(t *testing.T) {
	t.Parallel()

	at := &clock{at: radio.Epoch()}
	start := at.at
	s := newEmpty(t, at.now)

	s.Resize(panelOf(27))

	idle := playback.State{}
	s.observe(&idle)
	assert.False(t, s.streaming)
	assert.Equal(t, 25, s.listRows(), "the list takes every row below its header")

	st := radio.Playback()

	at.at = start.Add(time.Minute)
	s.observe(&st)
	assert.True(t, s.streaming)
	assert.Equal(t, 20, s.listRows(), "the NOW STREAMING block and the gap above it take five rows")
	assert.Equal(t, start.Add(time.Minute), s.since, "a new title restarts the age")

	at.at = start.Add(2 * time.Minute)
	s.observe(&st)
	assert.Equal(t, start.Add(time.Minute), s.since, "the same title keeps its age")
	assert.Equal(t, start.Add(2*time.Minute), s.seen)

	st.Queue[0].ID, st.Current = 8, 8

	at.at = start.Add(3 * time.Minute)
	s.observe(&st)
	assert.Equal(t, start.Add(3*time.Minute), s.since, "the same title on another entry restarts the age")

	st.Queue[0].Item = queue.Item{
		Source: source.LocalKey, Ref: "/music/a.flac", Title: "A", Artist: "", Album: "", Year: 0, Duration: 0,
	}
	s.observe(&st)
	assert.False(t, s.streaming, "a local track is not a station")

	s.Resize(panelOf(1))
	assert.Zero(t, s.listRows(), "a panel too low for the header shows no rows")
}

// TestRadioObserveReloads covers the stations loading again when the current stream says
// something new about itself, which shows the details it filled in. They do not load again when:
//   - the stream says nothing new.
//   - the stream says nothing at all.
//   - the view has not loaded the stations yet.
func TestRadioObserveReloads(t *testing.T) {
	t.Parallel()

	unloaded := newWith(t, &fakeLister{stations: boardStations(), err: nil}, &fakePlayer{}, time.Now)
	st := reportingPlayback()

	assert.Nil(t, unloaded.observe(&st), "the stations load when the view opens")

	s := radioWith(t, &fakePlayer{}, 27)
	quiet := radio.Playback()
	assert.Nil(t, s.observe(&quiet), "a stream that says nothing fills nothing")

	cmd := s.observe(&st)
	require.NotNil(t, cmd, "the stream's report fills the station's details")

	msg, ok := cmd().(stationsMsg)
	require.True(t, ok)
	assert.Equal(t, boardStations(), msg.stations)

	assert.Nil(t, s.observe(&st), "the same report loads nothing")

	st.Stream.Description = "Chilled beats"
	assert.NotNil(t, s.observe(&st), "a changed report loads the stations again")

	assert.Nil(t, s.observe(&quiet), "a stream that stops saying anything fills nothing")
}

// TestRadioLoadFailureReported covers a failure to list the stations being reported to the lineup
// as the radio's.
func TestRadioLoadFailureReported(t *testing.T) {
	t.Parallel()

	lineup := &fakeLineup{Catalog: nil, ctx: t.Context(), keys: nil, errs: nil}
	lister := &fakeLister{stations: nil, err: errRadio}
	s := New(runtimeOf(t, &fakePlayer{}, time.Now, lineup), &Deps{
		Stations: lister, Favorites: nil, Decoder: radio.Decoder, Directory: nil, Noter: nil, Adder: nil,
	})

	loaded(t, s, s.list())
	assert.Equal(t, []string{source.RadioKey}, lineup.keys)
	require.Len(t, lineup.errs, 1)
	require.ErrorIs(t, lineup.errs[0], errRadio)
}

// TestRadioResize covers fitting the view to the panel. The rows inside the border page the list,
// and Browse fits the stations that show below its search field and filters. A panel with no room
// closes Browse's open picker.
func TestRadioResize(t *testing.T) {
	t.Parallel()

	s, _, _ := browsingRadio(t)

	cmd, ok := s.Key(keymap.SortMenu, "")
	require.True(t, ok)
	settleView(t, s, cmd)
	require.True(t, s.Menu())

	settleView(t, s, s.Resize(panelOf(10)))
	assert.Equal(t, 10, s.rows)
	assert.True(t, s.Menu(), "a panel with room keeps the menu")

	settleView(t, s, s.Resize(layout.Rect{Col: 0, Row: 0, Width: 0, Height: 0}))
	assert.Equal(t, 0, s.rows)
	assert.False(t, s.Menu(), "a panel with no room closes the menu")
	assert.True(t, s.browse.Showing())

	assert.Nil(t, newEmpty(t, time.Now).Resize(panelOf(10)), "a view without Browse fits the list alone")
}
