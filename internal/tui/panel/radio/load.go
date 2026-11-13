// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"fmt"
	"maps"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// stationsMsg delivers the stations, or why they could not be loaded.
type stationsMsg struct {
	// err is why the stations could not be loaded, or nil.
	err error
	// stations are the stations, in display order.
	stations []Station
}

// action is what a key does with the station under the cursor, such as play.
type action func(ctx context.Context, ctrl view.Player, item *queue.Item) error

// Update handles the messages of the Radio view and its Browse, which arrive whether they show
// or not:
//   - the stations, whose failure to list goes to the lineup.
//   - each playback snapshot, which the view follows.
//   - a change to the stations or the favorites, after which it lists the stations again.
//   - the pages, pauses and lists of Browse, and the outcome of its adds.
//   - pasted text, which goes into Browse's search field while it has the focus.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was the Radio view's to handle.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case stationsMsg:
		if msg.err != nil {
			_, gen := s.rt.Lineup.Generation()

			s.rt.Lineup.Report(gen, source.RadioKey, msg.err)
		}

		s.land(&msg)

		return nil, true
	case view.PlaybackMsg:
		return s.observe(msg.State), true
	case ask.ChangedMsg:
		return s.changed(msg.Kind)
	case tea.PasteMsg:
		if !s.Typing() {
			return nil, false
		}

		return s.browse.Paste(form.OneLine(msg.Content)), true
	default:
		if s.browse == nil {
			return nil, false
		}

		return s.browse.Update(msg)
	}
}

// changed lists the stations again after the stations or the favorites changed, since the
// favorites list first.
//
// Parameters:
//   - kind: the library that changed.
//
// Returns:
//   - tea.Cmd: the command that lists the stations, or nil.
//   - bool: whether the change was one the view follows.
func (s *State) changed(kind changes.Kind) (tea.Cmd, bool) {
	switch kind {
	case changes.KindStations, changes.KindFavorites:
		return s.Reload(), true
	default:
		return nil, false
	}
}

// failedStreams returns the stream addresses of the stations that would not play since gofi
// started and have not played since, which Browse marks.
//
// Returns:
//   - map[string]bool: true for each such station's stream address.
func (s *State) failedStreams() map[string]bool {
	return maps.Clone(s.failed)
}

// land takes in the stations, or why they could not be loaded. It keeps the cursor on the
// station it was on, or on a station when that one is gone.
//
// Parameters:
//   - msg: the stations or the failure.
func (s *State) land(msg *stationsMsg) {
	s.loaded, s.err = true, msg.err

	if msg.err != nil {
		return
	}

	// The cursor stays on its station, which a change to the favorites may move.
	if s.pos.Cursor < len(s.stations) {
		url := s.stations[s.pos.Cursor].URL

		at := slices.IndexFunc(msg.stations, func(station Station) bool { return station.URL == url })
		if at >= 0 {
			s.pos.Cursor = at
		}
	}

	s.stations = slices.Clone(msg.stations)
	s.move("")
}

// list asks for the stations, outside the update loop.
//
// Returns:
//   - tea.Cmd: the command, which delivers a stationsMsg.
func (s *State) list() tea.Cmd {
	deps := s.deps

	return s.rt.Run(func(ctx context.Context) tea.Msg {
		found, err := stationRows(ctx, &deps)

		return stationsMsg{err: err, stations: found}
	})
}

// noteFailures marks the stations a snapshot's error names as failing to play, and unmarks the
// current station once it is heard without redialing. A station that fails while it plays is
// marked again, since its error names it.
//
// Parameters:
//   - st: the snapshot.
func (s *State) noteFailures(st *playback.State) {
	if item, ok := stations.Current(st); ok && st.Heard() && !st.Reconnecting {
		delete(s.failed, item.Ref)
	}

	streams, _ := stations.Failed(st)

	for _, stream := range streams {
		s.failed[stream] = true
	}
}

// play replaces the queue with a station and plays it, as gofi radio play does.
//
// Parameters:
//   - ctx: bounds the call.
//   - ctrl: the controller.
//   - item: the station.
//
// Returns:
//   - error: the controller failure.
func play(ctx context.Context, ctrl view.Player, item *queue.Item) error {
	err := ctrl.Play(ctx, []queue.Item{*item}, 0)
	if err != nil {
		return fmt.Errorf("play station: %w", err)
	}

	return nil
}

// enqueue appends a station to the queue.
//
// Parameters:
//   - ctx: bounds the call.
//   - ctrl: the controller.
//   - item: the station.
//
// Returns:
//   - error: the controller failure.
func enqueue(ctx context.Context, ctrl view.Player, item *queue.Item) error {
	err := ctrl.Add(ctx, []queue.Item{*item})
	if err != nil {
		return fmt.Errorf("add station: %w", err)
	}

	return nil
}

// itemOf returns the queue item that plays a station from its stream URL, as the remote
// control's radio.play builds it.
//
// Parameters:
//   - station: the station.
//
// Returns:
//   - queue.Item: the item, titled with the station's name, with the codec and bitrate known
//     of its stream.
func itemOf(station *Station) queue.Item {
	return stations.Item(station.Name, station.URL, station.Codec, station.Kbps)
}
