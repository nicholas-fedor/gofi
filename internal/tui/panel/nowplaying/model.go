// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Sources finds the connection of a source, whose lyrics capability fetches the lyrics of the
// source's tracks.
type Sources interface {
	// ByKey returns the connection of the source with a key, and whether gofi lists it.
	ByKey(key string) (source.Connection, bool)
}

// Reporter holds the scrobbler's latest report, which the Scrobble row shows.
type Reporter interface {
	// Report returns the latest report.
	Report() scrobble.Report
}

// Deps is what the Now playing view names and reports outside its runtime.
type Deps struct {
	// Reports holds the scrobbler's latest report, or is nil while nothing reports.
	Reports Reporter
	// ServiceName names a scrobbling service, such as Last.fm for [scrobble.Lastfm].
	ServiceName func(service string) string
	// SourceName names a source by key as the sidebar names it, with a server's host after it, such
	// as Navidrome · music.home.lan.
	SourceName func(key string) string
	// Sources finds the current track's source, which fetches the track's lyrics. It is nil without
	// sources.
	Sources Sources
}

// page is the page of the view that shows, either the current track's details or its lyrics.
type page int

// words are the lyrics the view holds for one track and how far the page scrolls them.
type words struct {
	// err is why the lyrics did not load, or nil.
	err error
	// lyrics are the track's lyrics, with no lines for a track without them.
	lyrics catalog.Lyrics
	// entry is the queue entry whose track the lyrics were asked for, or 0 before any was.
	entry uint64
	// scroll is how many rows of lyrics that are not synced scroll above the page.
	scroll int
	// loaded reports whether the lyrics, or why they did not load, have come.
	loaded bool
}

// State is the state of the Now playing view, which shows the current track large in the main
// panel's place.
type State struct {
	// rt is the player a double-click on the up next list drives and the latest snapshot.
	rt *view.Runtime
	// deps names the sources and the scrobbling services and holds the scrobbler's report.
	deps Deps
	// Output is what the audio output plays through, which the view's Output row names. It is the
	// zero device when it is not known.
	Output output.Device
	// words are the lyrics of the track the lyrics page last asked for.
	words words
	// area is the panel the view draws in, which sets how far lyrics scroll.
	area layout.Rect
	// page is the page that shows, which stays for the session.
	page page
	// shown reports whether the view shows in place of the open tab.
	shown bool
}

// The pages of the view.
const (
	// pageDetails shows the track's details and what plays next, and is the page the view opens on.
	pageDetails page = iota
	// pageLyrics shows the track's lyrics.
	pageLyrics
)

// helpTitle heads the view's keys in the help overlay.
const helpTitle = "NOW PLAYING"

// The Now playing view takes keys, messages, and the pointer through the view contract.
var _ view.NowPlaying = (*State)(nil)

// New returns the Now playing view, closed, with no output known yet.
//
// Parameters:
//   - rt: the player a double-click on the up next list drives, how its calls run, and the latest
//     playback snapshot.
//   - deps: the names of the sources and the scrobbling services, and the scrobbler's report.
//
// Returns:
//   - *State: the view.
func New(rt *view.Runtime, deps Deps) *State {
	return &State{
		rt: rt, deps: deps, Output: output.Device{},
		words: words{err: nil, entry: 0, lyrics: catalog.Lyrics{}, scroll: 0, loaded: false},
		area:  layout.Rect{}, page: pageDetails, shown: false,
	}
}

// Art returns the art tile of the current item's cover, or of the note while nothing is current. It
// returns none where no cover fits.
//
// Parameters:
//   - area: where the view's panel goes, including its border.
//
// Returns:
//   - []artwork.Want: the tile, or nil.
func (s *State) Art(area layout.Rect) []artwork.Want {
	size := tile(area)
	if size.Rows == 0 {
		return nil
	}

	key, ref := s.rt.State().Cover()

	return []artwork.Want{{Source: key, Album: ref, BG: theme.Background, Size: size, Sized: false, Ahead: false}}
}

// Close hides the view, or does nothing for a nil view.
func (s *State) Close() {
	if s != nil {
		s.shown = false
	}
}

// Crumbs returns the view's title, its place in the breadcrumb.
//
// Returns:
//   - []string: the title.
func (s *State) Crumbs() []string {
	return []string{viewTitle}
}

// Focused returns the row the shared keys act on, what plays.
//
// Returns:
//   - view.Row: the current item's row.
//   - bool: whether an item is current.
func (s *State) Focused() (view.Row, bool) {
	return view.PlayingRow(s.rt.State())
}

// Help returns the view's keys for the help overlay. Those are v, which switches between the
// details and the lyrics, and the keys that scroll lyrics that are not synced.
//
// Returns:
//   - keymap.Group: the group.
func (s *State) Help() keymap.Group {
	return keymap.Group{Title: helpTitle, Entries: []keymap.Entry{
		{Caps: keymap.ViewToggle, Text: "details / lyrics", Keys: []string{keymap.ViewToggle}},
		{
			Caps: "↑↓ " + keymap.ListDown + " " + keymap.ListUp, Text: "scroll lyrics",
			Keys: []string{keymap.Up, keymap.Down, keymap.ListDown, keymap.ListUp},
		},
	}}
}

// Marked appends no keys, since the Now playing view shows no favorite's mark.
//
// Parameters:
//   - keys: the keys so far.
//
// Returns:
//   - []favorites.Key: keys as they are.
func (s *State) Marked(keys []favorites.Key) []favorites.Key {
	return keys
}

// Menu reports whether the view shows an open menu, which the Now playing view never does.
//
// Returns:
//   - bool: always false.
func (s *State) Menu() bool {
	return false
}

// Open readies the view, which reads nothing as it opens.
//
// Returns:
//   - tea.Cmd: nil.
func (s *State) Open() tea.Cmd {
	return nil
}

// Resize takes the panel the view draws in, which sets how far its lyrics scroll.
//
// Parameters:
//   - area: the panel, border included.
//
// Returns:
//   - tea.Cmd: nil.
func (s *State) Resize(area layout.Rect) tea.Cmd {
	s.area = area

	return nil
}

// Show shows the view in place of the open tab.
//
// Returns:
//   - tea.Cmd: the fetch of the lyrics while the view shows their page, or nil.
func (s *State) Show() tea.Cmd {
	s.shown = true

	return s.fetch()
}

// Showing reports whether the view shows in place of the open tab, as a nil view never does.
//
// Returns:
//   - bool: whether it shows.
func (s *State) Showing() bool {
	return s != nil && s.shown
}

// Typing reports whether a field of the view has the focus, which the Now playing view never has,
// since it shows no field.
//
// Returns:
//   - bool: always false.
func (s *State) Typing() bool {
	return false
}

// Update follows each playback snapshot and takes the lyrics fetched. The output an audio output
// reports is kept, so the Output row still names it while nothing plays. While the lyrics page
// shows, a new current track has its lyrics fetched.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the lyrics' fetch, or nil.
//   - bool: whether the message was a snapshot or lyrics.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case view.PlaybackMsg:
		if msg.State.Output.SampleRate > 0 {
			s.Output = msg.State.Output
		}

		return s.fetch(), true
	case lyricsMsg:
		s.land(&msg)

		return nil, true
	default:
		return nil, false
	}
}
