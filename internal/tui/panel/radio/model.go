// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// listedStation is one row of the Radio view. Only the name and the URL are always known. The rest is
// blank until something reports it.
type listedStation struct {
	// Name is what the user calls the station.
	Name string
	// URL is the stream address, which plays the station.
	URL string
	// Genre is the station's genre, or "".
	Genre string
	// Codec labels the stream's codec as [audio.Codec.String] does, such as "MP3" or "VORBIS", or "".
	Codec string
	// Country is the station's country code, such as "US", or "".
	Country string
	// Logo is the link to the station's logo, which shows in the cover's place, or "".
	Logo string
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

// StationLister lists the stations the user keeps. Its calls run outside the update loop.
type StationLister interface {
	// Stations returns every station the user added.
	Stations(ctx context.Context) ([]stations.Station, error)
}

// StationFavorites tells which stations are favorites. Its calls run outside the update loop.
type StationFavorites interface {
	// FavoriteStations reports which of the stations with ids are favorites.
	FavoriteStations(ctx context.Context, ids []int64) (map[int64]bool, error)
}

// Deps is what the Radio view and its Browse list from and change outside the view's runtime.
type Deps struct {
	// Stations lists the stations the user keeps.
	Stations StationLister
	// Favorites marks the favorite stations, which the list shows first, or is nil while gofi
	// keeps no favorites.
	Favorites StationFavorites
	// Decoder tells what decodes a stream of a codec, labeled as the stations keep it, such as
	// gofi itself or ffmpeg.
	Decoder func(codec string) ffmpeg.Support
	// Directory is radio-browser.info, which Browse finds stations in, or nil to offer no Browse.
	Directory browse.Directory
	// Noter remembers the stations played from Browse, or is nil.
	Noter browse.Noter
	// Adder adds the stations Browse finds, or is nil.
	Adder browse.Adder
}

// State is the state of the Radio view: the stations, the cursor, when the title of the playing
// station last changed, and Browse, which shows in the list's place while it is open.
//
// It holds no lock, so only the update loop may use it.
type State struct {
	// rt is what the view reaches outside itself through.
	rt *view.Runtime
	// browse is Browse, or nil without a directory.
	browse *browse.Browser
	// since is when the stream title last changed.
	since time.Time
	// seen is when the latest playback snapshot arrived. The title's age counts up to it.
	seen time.Time
	// deps is what the view lists from.
	deps Deps
	// err is why the stations could not be loaded, or nil.
	err error
	// title is the stream title last seen, with the queue entry it was seen on.
	title streamKey
	// stations are the stations, in display order.
	stations []listedStation
	// failed holds the stream addresses of the stations that would not play since gofi started,
	// until each plays.
	failed map[string]bool
	// stream is what the current station's stream last said about itself. The stations load
	// again when it changes, because the report fills the station's unknown details.
	stream audio.Live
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

// streamKey identifies a stream title with the queue entry it was seen on, which makes the same
// title on another entry count as a change.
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

// The Radio view is a tab's view. The stations library lists the stations, and the favorites
// library marks the favorite ones.
var (
	_ view.View        = (*State)(nil)
	_ StationLister    = (*stations.Library)(nil)
	_ StationFavorites = (*favorites.Library)(nil)
)

// NewDeps returns what the Radio view lists from and changes.
//
// The caller passes a nil interface for each of the four optional dependencies it does not have,
// since the view tells a missing one by its nil.
//
// Parameters:
//   - lister: the stations the user keeps.
//   - favs: marks the favorite stations, or nil while gofi keeps no favorites.
//   - dir: radio-browser.info, which Browse finds stations in, or nil to offer no Browse.
//   - noter: remembers the stations played from Browse, or nil.
//   - adder: adds the stations Browse finds, or nil.
//   - decoder: tells what decodes a stream of a codec, such as gofi itself or ffmpeg.
//
// Returns:
//   - *Deps: the dependencies.
func NewDeps(
	lister StationLister, favs StationFavorites, dir browse.Directory, noter browse.Noter, adder browse.Adder,
	decoder func(codec string) ffmpeg.Support,
) *Deps {
	return &Deps{
		Stations: lister, Favorites: favs, Decoder: decoder, Directory: dir, Noter: noter, Adder: adder,
	}
}

// New returns the Radio view with no stations loaded and Browse closed.
//
// Parameters:
//   - rt: the player the play and add keys drive, how the view's calls and listings run, the
//     clock that dates title changes and the lineup its failures go to.
//   - deps: what lists the stations, marks the favorites and tells what decodes them, and the
//     directory Browse finds stations in with what notes and adds them.
//
// Returns:
//   - *State: the view, which loads nothing until Open or Load is called.
func New(rt *view.Runtime, deps *Deps) *State {
	return &State{
		rt: rt, deps: *deps, err: nil, since: time.Time{}, seen: time.Time{},
		browse: browse.New(rt, &browse.Deps{Directory: deps.Directory, Noter: deps.Noter, Adder: deps.Adder}),
		title:  streamKey{title: "", entry: 0}, stream: audio.Live{}, stations: nil, failed: map[string]bool{},
		pos: paging.Position{Cursor: 0, Offset: 0, Free: false}, rows: 0, loaded: false, streaming: false,
	}
}

// Tab returns the Radio tab, which has no find and lists no source.
//
// The sidebar counts each source's albums while the tab shows.
//
// Returns:
//   - view.Tab: the tab.
func Tab() view.Tab {
	return view.Tab{
		Title: title, Icon: style.IconRadio, Find: catalog.KindAll, Count: sourcelist.CountAlbums,
		Number: view.TabRadio, Finds: false, Browses: false,
	}
}

// Help returns the keys that add and find stations, which the help overlay names after the
// global groups while the stations show. While Browse shows in their place, it names Browse's own.
//
// Returns:
//   - keymap.Group: the RADIO group, or Browse's BROWSE group while Browse shows.
func (s *State) Help() keymap.Group {
	if s.browse.Showing() {
		return s.browse.Help()
	}

	return keymap.Group{Title: helpTitle, Entries: []keymap.Entry{
		{Caps: keymap.New, Text: "add station", Keys: []string{keymap.New}},
		{Caps: keymap.Edit, Text: "edit", Keys: []string{keymap.Edit}},
		{Caps: keymap.Import, Text: "import", Keys: []string{keymap.Import}},
		{Caps: keymap.Browse, Text: "browse", Keys: []string{keymap.Browse}},
	}}
}

// Open lists the stations the first time the view opens.
//
// Later openings keep the listing. The view lists the stations again when they or the favorites
// change.
//
// Returns:
//   - tea.Cmd: the command that lists the stations, or nil once they have loaded.
func (s *State) Open() tea.Cmd {
	if s.loaded {
		return nil
	}

	return s.list()
}

// Resize fits the view and Browse to the Radio panel, which pages the list's cursor and fits as
// many stations as Browse shows below its search field and filters. A panel with no room closes
// Browse's open picker.
//
// Parameters:
//   - area: the panel, border included.
//
// Returns:
//   - tea.Cmd: the commands for the stations Browse may now show, or nil.
func (s *State) Resize(area layout.Rect) tea.Cmd {
	if area.Height == 0 {
		s.browse.ClosePicker()
	}

	s.rows = max(area.Height-style.BorderCells, 0)

	s.move("")

	if s.browse == nil {
		return nil
	}

	return s.browse.Resize(s.rows)
}

// listRows returns how many stations fit below the list header. While a station is current, it
// leaves room for the NOW STREAMING block, as Draw does.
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
//   - key: the list key, or "" to only keep the cursor in range and the window within the
//     stations, where a scrollbar or the wheel may have moved it away from the cursor.
func (s *State) move(key string) {
	visible := s.listRows()

	s.pos.Cursor = paging.Moved(s.pos.Cursor, len(s.stations), visible, key)

	if key == "" {
		s.pos.Fit(visible, len(s.stations))

		return
	}

	s.pos.Show(visible, len(s.stations))
}

// observe takes in a playback snapshot. It notes whether a radio station is current. It also
// notes when its stream title last changed, since the snapshot has no time for it. When the
// current stream says something new about itself, the loaded stations load again, which shows in
// the list the details the report filled in. The stations the snapshot's error names are marked
// as failing to play, until each plays.
//
// Parameters:
//   - st: the snapshot.
//
// Returns:
//   - tea.Cmd: the command that loads the stations again, or nil.
func (s *State) observe(st *playback.State) tea.Cmd {
	var reload tea.Cmd

	// Stations the view has not asked for yet load when it opens.
	if st.Stream != s.stream {
		s.stream = st.Stream

		if s.loaded && st.Stream != (audio.Live{}) {
			reload = s.list()
		}
	}

	now := s.rt.Now()

	_, s.streaming = stations.Current(st)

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

// reload lists the stations again once the view has listed them, such as after a gofi radio
// command changed them. A view that has not listed them yet lists them when it opens.
//
// Returns:
//   - tea.Cmd: the command that lists the stations, or nil.
func (s *State) reload() tea.Cmd {
	if !s.loaded {
		return nil
	}

	return s.list()
}
