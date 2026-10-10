// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
)

// radioLister lists the radio stations the Radio view shows.
type radioLister interface {
	// Stations returns every station, in the order the view lists them.
	Stations(ctx context.Context) ([]radioStation, error)
}

// radioPlayer is the part of the playback controller the Radio view drives.
type radioPlayer interface {
	// Play replaces the queue with items and plays the one at start.
	Play(ctx context.Context, items []playback.Item, start int) error
	// Add appends items to the queue.
	Add(ctx context.Context, items []playback.Item) error
}

// radioDecoder is what decodes a station's stream.
type radioDecoder int

// radioStation is one row of the Radio view. Only the name and the URL are always known. The
// rest is blank until something reports it.
type radioStation struct {
	// name is what the user calls the station.
	name string
	// url is the stream address, which plays the station.
	url string
	// genre is the station's genre, or "".
	genre string
	// codec is the stream's codec as the list shows it, such as MP3, or "".
	codec string
	// country is the station's country code, such as US, or "".
	country string
	// kbps is the stream's bitrate in kilobits per second, or 0 when unknown.
	kbps int
	// decoder is what decodes the stream, or radioDecoderUnknown.
	decoder radioDecoder
	// variable marks a bitrate that varies, such as lossless audio's, which shows as approximate.
	variable bool
}

// radioStationsMsg delivers the stations, or why they could not be loaded.
type radioStationsMsg struct {
	// err is why the stations could not be loaded, or nil.
	err error
	// stations are the stations, in display order.
	stations []radioStation
}

// radioAction is what a key does with the station under the cursor, such as radioPlay.
type radioAction func(ctx context.Context, player radioPlayer, item playback.Item) error

// radioState is the state of the Radio view: the stations, the cursor, and when the title of
// the playing station last changed.
//
// It holds no lock, so only the update loop may use it.
type radioState struct {
	// lister loads the stations.
	lister radioLister
	// player receives the play and add commands.
	player radioPlayer
	// err is why the stations could not be loaded, or nil.
	err error
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// now returns the current time, which dates title changes.
	now func() time.Time
	// since is when the stream title last changed.
	since time.Time
	// seen is when the latest playback snapshot arrived. The title's age counts up to it.
	seen time.Time
	// title is the stream title last seen, keyed by the entry that carried it.
	title radioStreamKey
	// stations are the stations, in display order.
	stations []radioStation
	// pos is the cursor and the first visible row.
	pos list
	// rows is how many rows fit inside the panel, or 0 when not known yet.
	rows int
	// loaded reports whether the stations have arrived, or failed to.
	loaded bool
	// streaming reports whether the current entry is a radio station, which shows the NOW
	// STREAMING block below the list.
	streaming bool
}

// radioStreamKey identifies a stream title by the queue entry that carried it, so the same
// title on another entry counts as a change.
type radioStreamKey struct {
	// title is the stream title.
	title string
	// entry is the ID of the queue entry.
	entry uint64
}

// Decoders of a station's stream.
const (
	// radioDecoderUnknown means the stream's codec is not known yet.
	radioDecoderUnknown radioDecoder = iota
	// radioDecoderNative means gofi decodes the stream itself.
	radioDecoderNative
	// radioDecoderFFmpeg means ffmpeg decodes the stream.
	radioDecoderFFmpeg
	// radioDecoderNeedsFFmpeg means only ffmpeg decodes the stream, and it was not found.
	radioDecoderNeedsFFmpeg
)

// Keys of the Radio view, from the keymap board.
const (
	// radioAddKey adds the station under the cursor to the queue.
	radioAddKey = "a"
	// radioNewKey is the key the board gives to adding a station.
	radioNewKey = "n"
	// radioEditKey is the key the board gives to editing the station under the cursor.
	radioEditKey = "e"
	// radioImportKey is the key the board gives to importing stations from a playlist.
	radioImportKey = "i"
)

// Radio view layout.
const (
	// radioStreamRows is the height of the NOW STREAMING block: the label, the title and the
	// station line.
	radioStreamRows = 3
	// radioStreamGap is the blank space between the list and the NOW STREAMING block.
	radioStreamGap = 2
)

// newRadioState returns the Radio view with no stations loaded.
//
// Parameters:
//   - lister: loads the stations.
//   - player: receives the play and add commands.
//   - run: turns work into a command that runs outside the update loop, such as [Model]'s.
//   - now: returns the current time, such as [time.Now].
//
// Returns:
//   - *radioState: the view, which loads nothing until load is called.
func newRadioState(lister radioLister, player radioPlayer, run runFunc, now func() time.Time) *radioState {
	return &radioState{
		lister: lister, player: player, err: nil, run: run, now: now, since: time.Time{}, seen: time.Time{},
		title: radioStreamKey{title: "", entry: 0}, stations: nil, pos: list{cursor: 0, offset: 0}, rows: 0,
		loaded: false, streaming: false,
	}
}

// key handles a key press of the Radio view: the list keys move the cursor, enter plays the
// station under it, a adds it to the queue and ctrl+r loads the stations again. The view also
// takes the keys the keymap board gives to adding, editing and importing stations, which do
// nothing, so that n does not skip to the next track while the Radio view shows.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the view handled the key. Other keys, such as the playback keys, are left
//     to the caller.
func (s *radioState) key(key string) (tea.Cmd, bool) {
	switch key {
	case enterKey:
		return s.withStation(radioPlay), true
	case radioAddKey:
		return s.withStation(radioQueue), true
	case refreshKey:
		return s.load(), true
	case radioNewKey, radioEditKey, radioImportKey:
		return nil, true
	default:
		if !listMoves(key) {
			return nil, false
		}

		s.move(key)

		return nil, true
	}
}

// land takes in the stations, or why they could not be loaded, and keeps the cursor on a
// station.
//
// Parameters:
//   - msg: the stations or the failure.
func (s *radioState) land(msg *radioStationsMsg) {
	s.loaded, s.err = true, msg.err

	if msg.err != nil {
		return
	}

	s.stations = slices.Clone(msg.stations)
	s.move("")
}

// listRows returns how many stations fit below the list header, leaving room for the NOW
// STREAMING block while a station is current, as drawRadio does.
//
// Returns:
//   - int: the number of visible rows, at least 0.
func (s *radioState) listRows() int {
	rows := s.rows - headerRows
	if s.streaming && radioBlockFits(s.rows) {
		rows -= radioStreamGap + radioStreamRows
	}

	return max(rows, 0)
}

// load asks for the stations, outside the update loop.
//
// Returns:
//   - tea.Cmd: the command, which delivers a radioStationsMsg.
func (s *radioState) load() tea.Cmd {
	lister := s.lister

	return s.run(func(ctx context.Context) tea.Msg {
		found, err := lister.Stations(ctx)
		if err != nil {
			err = fmt.Errorf("load stations: %w", err)
		}

		return radioStationsMsg{err: err, stations: found}
	})
}

// move moves the cursor for a list key and keeps it in view.
//
// Parameters:
//   - key: the list key, or "" to only keep the cursor in range and in view.
func (s *radioState) move(key string) {
	visible := s.listRows()

	s.pos.cursor = moved(s.pos.cursor, len(s.stations), visible, key)
	s.pos.offset = scrolled(s.pos.offset, s.pos.cursor, visible)
}

// observe takes in a playback snapshot. It notes whether a radio station is current, and when
// its stream title last changed, since the snapshot carries no time for it.
//
// Parameters:
//   - st: the snapshot.
func (s *radioState) observe(st *playback.State) {
	now := s.now()

	_, s.streaming = radioCurrent(st)

	key := radioStreamKey{title: "", entry: 0}
	if s.streaming && st.StreamTitle != "" {
		key = radioStreamKey{title: st.StreamTitle, entry: st.Current}
	}

	if key != s.title || s.since.IsZero() {
		s.title, s.since = key, now
	}

	s.seen = now

	s.move("")
}

// resize takes the number of rows inside the panel, which pages the cursor.
//
// Parameters:
//   - rows: the rows inside the panel's border.
func (s *radioState) resize(rows int) {
	s.rows = rows

	s.move("")
}

// withStation hands the station under the cursor to fn as a queue item, outside the update loop.
//
// Parameters:
//   - fn: what to do with the station.
//
// Returns:
//   - tea.Cmd: the command, which delivers an errMsg when fn fails, or nil when the list is
//     empty.
func (s *radioState) withStation(fn radioAction) tea.Cmd {
	if s.pos.cursor >= len(s.stations) {
		return nil
	}

	item, player := radioItem(&s.stations[s.pos.cursor]), s.player

	return s.run(func(ctx context.Context) tea.Msg {
		err := fn(ctx, player, item)
		if err != nil {
			return errMsg{err: err}
		}

		return nil
	})
}

// radioPlay replaces the queue with a station and plays it, as gofi radio play does.
//
// Parameters:
//   - ctx: bounds the call.
//   - player: the controller.
//   - item: the station.
//
// Returns:
//   - error: the controller failure.
func radioPlay(ctx context.Context, player radioPlayer, item playback.Item) error {
	err := player.Play(ctx, []playback.Item{item}, 0)
	if err != nil {
		return fmt.Errorf("play station: %w", err)
	}

	return nil
}

// radioQueue appends a station to the queue.
//
// Parameters:
//   - ctx: bounds the call.
//   - player: the controller.
//   - item: the station.
//
// Returns:
//   - error: the controller failure.
func radioQueue(ctx context.Context, player radioPlayer, item playback.Item) error {
	err := player.Add(ctx, []playback.Item{item})
	if err != nil {
		return fmt.Errorf("add station: %w", err)
	}

	return nil
}

// radioItem returns the queue item that plays a station from its stream URL, as the remote
// control's radio.play builds it.
//
// Parameters:
//   - station: the station.
//
// Returns:
//   - playback.Item: the item, titled with the station's name.
func radioItem(station *radioStation) playback.Item {
	return playback.Item{
		Source: radio.Name, Ref: station.url, Title: station.name, Artist: "", Album: "", Format: playback.Format{},
		Year: 0, Duration: 0,
	}
}

// radioCurrent returns the current entry's item when it plays a radio station. It reads the
// queue rather than current, which swaps in the stream title.
//
// Parameters:
//   - st: the playback state.
//
// Returns:
//   - playback.Item: the station's item, or the zero item.
//   - bool: whether a radio station is current.
func radioCurrent(st *playback.State) (playback.Item, bool) {
	idx := st.Index()
	if idx < 0 || st.Queue[idx].Item.Source != radio.Name {
		return playback.Item{}, false
	}

	return st.Queue[idx].Item, true
}
