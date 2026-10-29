// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radio"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radiobrowse"
)

// fakeRadioLister serves the Radio view's stations from memory.
type fakeRadioLister struct {
	// stations are the stations it lists.
	stations []radio.Station
	// mu guards stations.
	mu sync.Mutex
}

// boardClock is a clock the board views' tests move by hand.
type boardClock struct {
	// at is the time the clock reads.
	at time.Time
}

// list returns the stations.
//
// Parameters:
//   - ctx: unused.
//
// Returns:
//   - []radio.Station: the stations.
//   - error: nil.
func (f *fakeRadioLister) list(context.Context) ([]radio.Station, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]radio.Station(nil), f.stations...), nil
}

// add appends a station to those it lists.
//
// Parameters:
//   - station: the station.
func (f *fakeRadioLister) add(station radio.Station) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.stations = append(f.stations, station)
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
//   - runFunc: the runner.
func testRun(t *testing.T) runFunc {
	t.Helper()

	return func(fn func(ctx context.Context) tea.Msg) tea.Cmd {
		return func() tea.Msg { return fn(t.Context()) }
	}
}

// radioBoardStations returns the stations the Radio board lists, in its order, with what the
// board says decodes each.
//
// Returns:
//   - []radio.Station: the stations.
func radioBoardStations() []radio.Station {
	stored := designtest.RadioStations()
	listed := make([]radio.Station, 0, len(stored))

	for i := range stored {
		listed = append(listed, radio.Listed(&stored[i], designtest.RadioDecoder(stored[i].Codec)))
	}

	return listed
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

	return radioViewOf(t, st, radioBoardStations(), designtest.RadioCursor)
}

// radioViewOf returns a Radio view as the boards show it. The stations in listed have loaded with
// the cursor on a station, and the stream title has been on air for 0:42.
//
// Parameters:
//   - t: the test.
//   - st: the playback state the view observes.
//   - listed: the stations it lists.
//   - cursor: the station under the cursor.
//
// Returns:
//   - *radio.State: the view.
func radioViewOf(t *testing.T, st *playback.State, listed []radio.Station, cursor int) *radio.State {
	t.Helper()

	clock := &boardClock{at: designtest.RadioEpoch()}
	log := zerolog.Nop()
	lister := &fakeRadioLister{stations: listed, mu: sync.Mutex{}}
	rs := radio.New(radio.Deps{
		Stations: lister.list, Ctrl: nil, Call: testCall(t), Run: testRun(t), Now: clock.now, Log: &log,
	})

	rs.Resize(designtest.RadioPanel().Height - style.BorderCells)
	landRadio(t, rs, rs.Load())
	rs.Observe(st)

	clock.at = clock.at.Add(designtest.RadioAge)
	rs.Observe(st)

	for range cursor {
		_, handled := rs.Key(keymap.Down)
		require.True(t, handled)
	}

	return rs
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

// settleBrowse runs cmd and every command the messages it delivers start in Browse, until none
// is left. Timers are not run, so a pause in typing never ends on its own.
//
// Parameters:
//   - t: the test.
//   - bs: Browse.
//   - cmd: the command, or nil.
func settleBrowse(t *testing.T, bs *radiobrowse.State, cmd tea.Cmd) {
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
		default:
			follow, ok := bs.Update(msg)
			require.True(t, ok, "a message of Browse: %T", msg)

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
