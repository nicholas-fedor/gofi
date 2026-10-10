// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
)

// radioLister lists the radio stations the Radio view shows.
type radioLister interface {
	// Stations returns every station, in the order the view lists them.
	Stations(ctx context.Context) ([]radioStation, error)
}

// radioStation is one row of the Radio view. Only the name and the URL are always known. The
// rest is blank until something reports it.
type radioStation struct {
	// name is what the user calls the station.
	name string
	// url is the stream address, which plays the station.
	url string
	// genre is the station's genre, or "".
	genre string
	// codec labels the stream's codec as [audio.CodecLabel] does, such as MP3 or VORBIS, or "".
	codec string
	// country is the station's country code, such as US, or "".
	country string
	// kbps is the stream's bitrate in kilobits per second, or 0 when unknown.
	kbps int
	// decoder is what decodes the stream, or [audio.DecoderUnknown] while the codec is unknown.
	decoder audio.Decoder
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
type radioAction func(ctx context.Context, player queuer, item playback.Item) error

// radioState is the state of the Radio view: the stations, the cursor, and when the title of
// the playing station last changed.
//
// It holds no lock, so only the update loop may use it.
type radioState struct {
	// since is when the stream title last changed.
	since time.Time
	// seen is when the latest playback snapshot arrived. The title's age counts up to it.
	seen time.Time
	// lister loads the stations.
	lister radioLister
	// player receives the play and add commands.
	player queuer
	// err is why the stations could not be loaded, or nil.
	err error
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// now returns the current time, which dates title changes.
	now func() time.Time
	// title is the stream title last seen, keyed by the entry that carried it.
	title radioStreamKey
	// stations are the stations, in display order.
	stations []radioStation
	// stream is what the current station's stream last said about itself. The stations load
	// again when it changes, because the report fills the station's unknown details.
	stream playback.Stream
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
func newRadioState(lister radioLister, player queuer, run runFunc, now func() time.Time) *radioState {
	return &radioState{
		lister: lister, player: player, err: nil, run: run, now: now, since: time.Time{}, seen: time.Time{},
		title: radioStreamKey{title: "", entry: 0}, stream: playback.Stream{}, stations: nil,
		pos: list{cursor: 0, offset: 0}, rows: 0, loaded: false, streaming: false,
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
	s.pos.offset = scrolled(s.pos.offset, s.pos.cursor, visible, len(s.stations))
}

// observe takes in a playback snapshot. It notes whether a radio station is current, and when
// its stream title last changed, since the snapshot carries no time for it. When the current
// stream says something new about itself, the loaded stations load again, so the details the
// report filled in show in the list.
//
// Parameters:
//   - st: the snapshot.
//
// Returns:
//   - tea.Cmd: the command that loads the stations again, or nil.
func (s *radioState) observe(st *playback.State) tea.Cmd {
	var reload tea.Cmd

	// Stations the view has not asked for yet load when it opens.
	if st.Stream != s.stream {
		s.stream = st.Stream

		if s.loaded && st.Stream != (playback.Stream{}) {
			reload = s.load()
		}
	}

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

	return reload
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
func radioPlay(ctx context.Context, player queuer, item playback.Item) error {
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
func radioQueue(ctx context.Context, player queuer, item playback.Item) error {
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
//   - playback.Item: the item, titled with the station's name, with the codec and bitrate known
//     of its stream.
func radioItem(station *radioStation) playback.Item {
	return stationItem(station.name, station.url, station.codec, station.kbps)
}

// stationItem returns the queue item that plays a station from its stream URL.
//
// Parameters:
//   - name: the station's name, which titles the item.
//   - url: the stream URL.
//   - codec: the stream's codec label, or "".
//   - kbps: the stream's bitrate in kilobits per second, or 0.
//
// Returns:
//   - playback.Item: the item.
func stationItem(name, url, codec string, kbps int) playback.Item {
	return playback.Item{
		Source: radio.Name, Ref: url, Title: name, Artist: "", Album: "", AlbumRef: "",
		Format: playback.Format{Codec: codec, BitDepth: 0, SampleRate: 0, Bitrate: kbps}, Gain: playback.Gain{},
		Year: 0, Disc: 0, Number: 0, TrackCount: 0, Duration: 0,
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
