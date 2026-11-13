// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	radiotest "github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// fakeRadioLister serves the Radio view's stations from memory, and marks its favorites.
type fakeRadioLister struct {
	// favorites holds the IDs of the favorite stations.
	favorites map[int64]bool
	// stations are the stations it lists.
	stations []stations.Station
	// mu guards stations and favorites.
	mu sync.Mutex
}

// boardClock is a clock the board views' tests move by hand.
type boardClock struct {
	// at is the time the clock reads.
	at time.Time
}

// Stations returns the stations.
//
// Parameters:
//   - ctx: unused.
//
// Returns:
//   - []stations.Station: the stations.
//   - error: nil.
func (f *fakeRadioLister) Stations(context.Context) ([]stations.Station, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.stations), nil
}

// FavoriteStations marks the favorite stations.
//
// Parameters:
//   - ctx: unused.
//   - ids: unused, as every favorite is marked.
//
// Returns:
//   - map[int64]bool: true for the ID of each favorite station.
//   - error: nil.
func (f *fakeRadioLister) FavoriteStations(context.Context, []int64) (map[int64]bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return maps.Clone(f.favorites), nil
}

// add appends a station to those it lists.
//
// Parameters:
//   - station: the station.
func (f *fakeRadioLister) add(station *stations.Station) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.stations = append(f.stations, *station)
}

// now returns the time the clock reads.
//
// Returns:
//   - time.Time: the time.
func (c *boardClock) now() time.Time {
	return c.at
}

// testRun returns a runner that runs work at once under the test's context, as a stand-in
// for [Model]'s.
//
// Parameters:
//   - t: the test, whose context the work runs under.
//
// Returns:
//   - ask.Run: the runner.
func testRun(t *testing.T) ask.Run {
	t.Helper()

	return func(fn func(ctx context.Context) tea.Msg) tea.Cmd {
		return func() tea.Msg { return fn(t.Context()) }
	}
}

// radioBoardLister returns a lister of the stations the Radio board lists, in its order, none of
// them a favorite. Each is numbered from 1 in that order, so a favorite marks one station.
//
// Returns:
//   - *fakeRadioLister: the lister.
func radioBoardLister() *fakeRadioLister {
	stored := radiotest.BoardStations()
	for i := range stored {
		stored[i].ID = int64(i + 1)
	}

	return &fakeRadioLister{favorites: map[int64]bool{}, stations: stored, mu: sync.Mutex{}}
}

// radioBoardView returns the Radio view the board shows. The stations have loaded with NTS Radio 1
// under the cursor, and the stream title has been on air for 0:42.
//
// Parameters:
//   - t: the test.
//   - st: the playback state the view observes.
//
// Returns:
//   - *radio.State: the view.
func radioBoardView(t *testing.T, st *playback.State) *radio.State {
	t.Helper()

	return radioViewOf(t, st, radioBoardLister(), nil, radiotest.RadioCursor)
}

// radioViewOf returns a Radio view as the boards show it, with what the board says decodes each
// station. The stations lister lists have loaded with the cursor on a station, and the stream
// title has been on air for 0:42.
//
// Parameters:
//   - t: the test.
//   - st: the playback state the view observes.
//   - lister: the stations it lists and their favorites.
//   - dir: the directory Browse asks, or nil for no Browse.
//   - cursor: the station under the cursor.
//
// Returns:
//   - *radio.State: the view.
func radioViewOf(
	t *testing.T, st *playback.State, lister *fakeRadioLister, dir browse.Directory, cursor int,
) *radio.State {
	t.Helper()

	clock := &boardClock{at: radiotest.Epoch()}
	log := zerolog.Nop()
	rs := radio.New(&panelview.Runtime{
		Ctx: t.Context(), Run: testRun(t), Player: nil,
		Lineup:    active.NewSources(t.Context(), sourcelist.NewFollower(nil)).ForTab(sourcelist.CountAlbums, &log, radio.Title),
		Favorites: nil, Call: testCall(t), Load: nil, State: nil, Gone: nil, Now: clock.now,
	}, &radio.Deps{
		Stations: lister, Favorites: lister, Decoder: radiotest.Decoder, Directory: dir, Noter: nil, Adder: nil,
	})

	rs.Resize(radiotest.Panel())
	landRadio(t, rs, rs.Load())
	observeRadio(rs, st)

	clock.at = clock.at.Add(radiotest.RadioAge)
	observeRadio(rs, st)

	for range cursor {
		_, handled := rs.Key(keymap.Down, "")
		require.True(t, handled)
	}

	return rs
}

// useRadio makes a Radio view over the model's runtime the model's Radio tab, listing what lister
// lists with what the board says decodes each station.
//
// Parameters:
//   - m: the model.
//   - lister: the stations and their favorites.
func useRadio(m *Model, lister *fakeRadioLister) {
	deps := m.radioDeps()

	deps.Stations, deps.Favorites, deps.Decoder = lister, lister, radiotest.Decoder

	m.view.radio = radio.New(m.runtime(panelview.TabRadio), deps)
	m.view.register(panelview.TabRadio, m.view.radio)
}

// observeRadio hands the Radio view a playback snapshot.
//
// Parameters:
//   - rs: the view.
//   - st: the snapshot.
func observeRadio(rs *radio.State, st *playback.State) {
	_, _ = rs.Update(panelview.PlaybackMsg{State: st})
}

// landRadio runs a load of the Radio view and hands it what the load delivers.
//
// Parameters:
//   - t: the test.
//   - rs: the view.
//   - cmd: the load.
func landRadio(t *testing.T, rs *radio.State, cmd tea.Cmd) {
	t.Helper()

	require.NotNil(t, cmd)

	_, ok := rs.Update(cmd())
	require.True(t, ok, "the load delivers the stations")
}

// settleRadio runs cmd and every command the messages it delivers start in the Radio view, until
// none is left. Timers are not run, so a pause in Browse's typing never ends on its own. A request
// the view makes of the TUI goes no further.
//
// Parameters:
//   - t: the test.
//   - rs: the view.
//   - cmd: the command, or nil.
func settleRadio(t *testing.T, rs *radio.State, cmd tea.Cmd) {
	t.Helper()

	queue := []tea.Cmd{cmd}

	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case tea.BatchMsg:
			queue = append(queue, msg...)
		case nil:
			// The command delivered nothing.
		case ask.ToastMsg:
			// The TUI pushes the toast.
		default:
			follow, ok := rs.Update(msg)
			require.True(t, ok, "a message of the Radio view: %T", msg)

			queue = append(queue, follow)
		}
	}
}

// clickRadio clicks the first zone with a tag in the rig's frame, after the double-click time. Then
// it runs what the click starts.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - tag: the zone's tag.
func clickRadio(t *testing.T, r *radioRig, tag any) {
	t.Helper()

	col, row := zoneCell(t, r.m, tag)
	r.m.pointer.at = r.m.pointer.at.Add(-time.Hour)

	drain(t, r.m, send(r.m, tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
}

// zoneCell returns the first cell of the zone with a tag in the frame the model keeps.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//   - tag: the zone's tag.
//
// Returns:
//   - int: the column.
//   - int: the row.
func zoneCell(t *testing.T, m *Model, tag any) (int, int) {
	t.Helper()

	for _, zone := range m.pointer.zones {
		if zone.Tag == tag {
			return zone.Col, zone.Row
		}
	}

	require.Failf(t, "no zone", "%#v", tag)

	return 0, 0
}
