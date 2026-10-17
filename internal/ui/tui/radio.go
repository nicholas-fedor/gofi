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
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// radioLister lists the radio stations the Radio view shows.
type radioLister interface {
	// Stations returns every station, in the order the view lists them.
	Stations(ctx context.Context) ([]radioStation, error)
}

// radioStation is one row of the Radio view. Only the name and the URL are always known. The
// rest is blank until something reports it.
type radioStation struct {
	// added is when the station was added, which tells it from a later station that takes its
	// ID, or the zero time for a station the user did not add.
	added time.Time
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
	// id identifies the station the user added, or is 0 for one played from Browse.
	id int64
	// variable marks a bitrate that varies, such as lossless audio's, which shows as approximate.
	variable bool
	// favorite reports whether the station is a favorite, which the list marks and lists first.
	favorite bool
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
	// browse is Browse, once it has opened, or nil before. It keeps its search while the list
	// shows.
	browse *browseState
	// finder is what Browse works with.
	finder radioFinder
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
	pos paging.Position
	// rows is how many rows fit inside the panel, or 0 when not known yet.
	rows int
	// loaded reports whether the stations have arrived, or failed to.
	loaded bool
	// streaming reports whether the current entry is a radio station, which shows the NOW
	// STREAMING block below the list.
	streaming bool
	// browseOpen reports whether Browse shows in place of the list.
	browseOpen bool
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
	// radioNewKey opens the Add station dialog.
	radioNewKey = "n"
	// radioEditKey opens the Edit station dialog of the station under the cursor.
	radioEditKey = "e"
	// radioImportKey opens the Import M3U/PLS dialog.
	radioImportKey = "i"
	// radioBrowseKey opens Browse, which finds stations in radio-browser.info.
	radioBrowseKey = "b"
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
		lister: lister, player: player, browse: nil, finder: radioFinder{root: nil, dir: nil, noter: nil, adder: nil},
		err: nil, run: run, now: now, since: time.Time{}, seen: time.Time{}, title: radioStreamKey{title: "", entry: 0},
		stream: playback.Stream{}, stations: nil, pos: paging.Position{Cursor: 0, Offset: 0}, rows: 0, loaded: false,
		streaming: false, browseOpen: false,
	}
}

// key handles a key press of the Radio view's list: the list keys move the cursor, enter plays
// the station under it, a adds it to the queue and ctrl+r loads the stations again. The model
// takes the keys that open the dialogs and Browse first.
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
	case keymap.Enter:
		return s.withStation(radioPlay), true
	case radioAddKey:
		return s.withStation(radioQueue), true
	case keymap.Refresh:
		return s.load(), true
	default:
		if !paging.Moves(key) {
			return nil, false
		}

		s.move(key)

		return nil, true
	}
}

// land takes in the stations, or why they could not be loaded, and keeps the cursor on the
// station it was on, or on a station when that one is gone.
//
// Parameters:
//   - msg: the stations or the failure.
func (s *radioState) land(msg *radioStationsMsg) {
	s.loaded, s.err = true, msg.err

	if msg.err != nil {
		return
	}

	// The cursor stays on its station, which a change to the favorites may move.
	if s.pos.Cursor < len(s.stations) {
		url := s.stations[s.pos.Cursor].url

		at := slices.IndexFunc(msg.stations, func(station radioStation) bool { return station.url == url })
		if at >= 0 {
			s.pos.Cursor = at
		}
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
	rows := s.rows - table.HeaderRows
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

	s.pos.Cursor = paging.Moved(s.pos.Cursor, len(s.stations), visible, key)
	s.pos.Offset = paging.Scrolled(s.pos.Offset, s.pos.Cursor, visible, len(s.stations))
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

// resize takes the number of rows inside the panel, which pages the cursor and fits Browse.
//
// Parameters:
//   - rows: the rows inside the panel's border.
//
// Returns:
//   - tea.Cmd: the commands for the stations Browse may now show, or nil.
func (s *radioState) resize(rows int) tea.Cmd {
	s.rows = rows

	s.move("")

	if s.browse == nil {
		return nil
	}

	return s.browse.resize(rows - browseHead)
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
	if s.pos.Cursor >= len(s.stations) {
		return nil
	}

	item, player := radioItem(&s.stations[s.pos.Cursor]), s.player

	return s.run(func(ctx context.Context) tea.Msg {
		err := fn(ctx, player, item)
		if err != nil {
			return errMsg{err: err}
		}

		return nil
	})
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
		Source: sources.RadioKey, Ref: url, Title: name, Artist: "", Album: "", AlbumRef: "",
		From:   playback.Origin{Source: "", Ref: ""},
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
	if idx < 0 || st.Queue[idx].Item.Source != sources.RadioKey {
		return playback.Item{}, false
	}

	return st.Queue[idx].Item, true
}
