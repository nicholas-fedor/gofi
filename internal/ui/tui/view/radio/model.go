// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/player"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// Station is one row of the Radio view. Only the name and the URL are always known. The rest is
// blank until something reports it.
type Station struct {
	// Added is when the station was added, which tells it from a later station that takes its ID,
	// or the zero time for a station the user did not add.
	Added time.Time
	// Name is what the user calls the station.
	Name string
	// URL is the stream address, which plays the station.
	URL string
	// Genre is the station's genre, or "".
	Genre string
	// Codec labels the stream's codec as [media.Codec.String] does, such as MP3 or VORBIS, or "".
	Codec string
	// Country is the station's country code, such as US, or "".
	Country string
	// Kbps is the stream's bitrate in kilobits per second, or 0 when unknown.
	Kbps int
	// Decoder is what decodes the stream, or [ffmpeg.SupportUnknown] while the codec is unknown.
	Decoder ffmpeg.Support
	// ID identifies the station the user added.
	ID int64
	// Variable marks a bitrate that varies, such as lossless audio's, which shows as approximate.
	Variable bool
	// Favorite reports whether the station is a favorite, which the list marks and lists first.
	Favorite bool
}

// Controls is the part of the playback controller the Radio view's keys drive.
type Controls interface {
	// Play replaces the queue with items and plays the one at start.
	Play(ctx context.Context, items []playback.Item, start int) error
	// Add appends items to the queue.
	Add(ctx context.Context, items []playback.Item) error
}

// Deps is what the Radio view lists from and drives outside itself.
type Deps struct {
	// Stations returns every station, in the order the view lists them. It runs outside the update
	// loop.
	Stations func(ctx context.Context) ([]Station, error)
	// Ctrl receives the play and add commands.
	Ctrl Controls
	// Call turns a controller call into a command that runs outside the update loop and reports
	// its failure.
	Call func(fn func(ctx context.Context) error) tea.Cmd
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
	// Now returns the current time, which dates title changes.
	Now func() time.Time
	// Log receives the failures to list the stations.
	Log *zerolog.Logger
}

// State is the state of the Radio view: the stations, the cursor, and when the title of the
// playing station last changed.
//
// It holds no lock, so only the update loop may use it.
type State struct {
	// since is when the stream title last changed.
	since time.Time
	// seen is when the latest playback snapshot arrived. The title's age counts up to it.
	seen time.Time
	// deps is what the view lists from and drives.
	deps Deps
	// err is why the stations could not be loaded, or nil.
	err error
	// title is the stream title last seen, keyed by the entry that carried it.
	title streamKey
	// stations are the stations, in display order.
	stations []Station
	// failed holds the stream addresses of the stations that would not play since gofi started,
	// until each plays.
	failed map[string]bool
	// stream is what the current station's stream last said about itself. The stations load
	// again when it changes, because the report fills the station's unknown details.
	stream media.Live
	// pos is the cursor and the first visible row.
	pos paging.Position
	// rows is how many rows fit inside the panel, or 0 when not known yet.
	rows int
	// loaded reports whether the stations have arrived, or failed to.
	loaded bool
	// streaming reports whether the current entry is a radio station, which shows the NOW
	// STREAMING block below the list.
	streaming bool
}

// streamKey identifies a stream title by the queue entry that carried it, so the same title on
// another entry counts as a change.
type streamKey struct {
	// title is the stream title.
	title string
	// entry is the ID of the queue entry.
	entry uint64
}

// Radio view layout.
const (
	// streamRows is the height of the NOW STREAMING block: the label, the title and the station
	// line.
	streamRows = 3
	// streamGap is the blank space between the list and the NOW STREAMING block.
	streamGap = 2
)

// New returns the Radio view with no stations loaded.
//
// Parameters:
//   - deps: what lists the stations, the controller the play and add keys drive, how its calls
//     and the listing run, the clock that dates title changes, and where the failures to list go.
//
// Returns:
//   - *State: the view, which loads nothing until Open or Load is called.
func New(deps Deps) *State {
	return &State{
		deps: deps, err: nil, since: time.Time{}, seen: time.Time{}, title: streamKey{title: "", entry: 0},
		stream: media.Live{}, stations: nil, failed: map[string]bool{}, pos: paging.Position{Cursor: 0, Offset: 0},
		rows: 0, loaded: false, streaming: false,
	}
}

// Listed returns a station the user added as the Radio view lists it, with what decodes its
// stream. It is no favorite until the caller marks it one.
//
// Parameters:
//   - station: the station, as the store keeps it.
//   - decoder: what decodes its stream.
//
// Returns:
//   - Station: the row.
func Listed(station *stations.Station, decoder ffmpeg.Support) Station {
	return Station{
		Added: station.Added, Name: station.Name, URL: station.URL, Genre: station.Genre, Codec: station.Codec,
		Country: station.Country, Kbps: station.Kbps, Decoder: decoder, ID: station.ID, Variable: station.Variable,
		Favorite: false,
	}
}

// Load asks for the stations, outside the update loop.
//
// Returns:
//   - tea.Cmd: the command, which delivers the stations to Update.
func (s *State) Load() tea.Cmd {
	return s.list()
}

// Observe takes in a playback snapshot. It notes whether a radio station is current, and when
// its stream title last changed, since the snapshot carries no time for it. When the current
// stream says something new about itself, the loaded stations load again, so the details the
// report filled in show in the list. The stations the snapshot's error names are marked as
// failing to play, until each plays.
//
// Parameters:
//   - st: the snapshot.
//
// Returns:
//   - tea.Cmd: the command that loads the stations again, or nil.
func (s *State) Observe(st *playback.State) tea.Cmd {
	var reload tea.Cmd

	// Stations the view has not asked for yet load when it opens.
	if st.Stream != s.stream {
		s.stream = st.Stream

		if s.loaded && st.Stream != (media.Live{}) {
			reload = s.list()
		}
	}

	now := s.deps.Now()

	_, s.streaming = player.Station(st)

	key := streamKey{title: "", entry: 0}
	if s.streaming && st.StreamTitle != "" {
		key = streamKey{title: st.StreamTitle, entry: st.Current}
	}

	if key != s.title || s.since.IsZero() {
		s.title, s.since = key, now
	}

	s.seen = now

	s.noteFailures(st)
	s.move("")

	return reload
}

// Open lists the stations the first time the view opens. Later openings keep the listing, which
// Load and Reload bring up to date.
//
// Returns:
//   - tea.Cmd: the command that lists the stations, or nil once they have loaded.
func (s *State) Open() tea.Cmd {
	if s.loaded {
		return nil
	}

	return s.list()
}

// Reload lists the stations again once the view has listed them, such as after a gofi radio
// command changed them. A view that has not listed them yet lists them when it opens.
//
// Returns:
//   - tea.Cmd: the command that lists the stations, or nil.
func (s *State) Reload() tea.Cmd {
	if !s.loaded {
		return nil
	}

	return s.list()
}

// Resize takes the number of rows inside the panel, which pages the cursor.
//
// Parameters:
//   - rows: the rows inside the panel's border.
func (s *State) Resize(rows int) {
	s.rows = rows

	s.move("")
}

// listRows returns how many stations fit below the list header, leaving room for the NOW
// STREAMING block while a station is current, as Draw does.
//
// Returns:
//   - int: the number of visible rows, at least 0.
func (s *State) listRows() int {
	rows := s.rows - table.HeaderRows
	if s.streaming && blockFits(s.rows) {
		rows -= streamGap + streamRows
	}

	return max(rows, 0)
}

// move moves the cursor for a list key and keeps it in view.
//
// Parameters:
//   - key: the list key, or "" to only keep the cursor in range and in view.
func (s *State) move(key string) {
	visible := s.listRows()

	s.pos.Cursor = paging.Moved(s.pos.Cursor, len(s.stations), visible, key)
	s.pos.Offset = paging.Scrolled(s.pos.Offset, s.pos.Cursor, visible, len(s.stations))
}
