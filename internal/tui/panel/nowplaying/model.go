// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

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
	// SourceName names a source by key as the sidebar names it, with a server's host after it,
	// such as Navidrome · music.home.lan.
	SourceName func(key string) string
}

// State is the state of the Now playing view, which shows the current track large in the main
// panel's place.
type State struct {
	// rt is the player a double-click on the up next list drives and the latest snapshot.
	rt *view.Runtime
	// deps names the sources and the scrobbling services and holds the scrobbler's report.
	deps Deps
	// Output is what the audio output plays through, which the view's Output row names. It is
	// the zero device when it is not known.
	Output output.Device
	// shown reports whether the view shows in place of the open tab.
	shown bool
}

// The Now playing view takes keys, messages and the pointer through the view contract.
var _ view.NowPlaying = (*State)(nil)

// New returns the Now playing view, closed, with no output known yet.
//
// Parameters:
//   - rt: the player a double-click on the up next list drives, how its calls run and the
//     latest playback snapshot.
//   - deps: what names the sources and the scrobbling services, and the scrobbler's report.
//
// Returns:
//   - *State: the view.
func New(rt *view.Runtime, deps Deps) *State {
	return &State{rt: rt, deps: deps, Output: output.Device{}, shown: false}
}

// Art returns the art tile of the current item's cover, which the view shows, or none while
// nothing is current or no cover fits.
//
// Parameters:
//   - area: where the view's panel goes, including its border.
//
// Returns:
//   - []artwork.Want: the tile, or nil.
func (s *State) Art(area layout.Rect) []artwork.Want {
	item, ok := s.rt.State().NowPlaying()
	if !ok {
		return nil
	}

	size := tile(area)
	if size.Rows == 0 {
		return nil
	}

	return []artwork.Want{{Source: item.Source, Album: item.AlbumRef, BG: theme.Background, Size: size}}
}

// Close hides the view. A nil view, as a TUI without one leaves it, has nothing to hide.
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

// Focused returns the row the shared keys act on: what plays.
//
// Returns:
//   - view.Row: the current item's row.
//   - bool: whether an item is current.
func (s *State) Focused() (view.Row, bool) {
	item, _ := s.rt.State().CurrentItem()
	if item.Source == "" {
		return view.Row{}, false
	}

	return view.ItemRow(&item), true
}

// Help returns a group with no entries, so the help overlay lists only the global groups over
// the view.
//
// Returns:
//   - keymap.Group: the empty group.
func (s *State) Help() keymap.Group {
	return keymap.Group{Title: "", Entries: nil}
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

// Resize fits the view to the main panel, which it lays out as it draws.
//
// Parameters:
//   - area: unused.
//
// Returns:
//   - tea.Cmd: nil.
func (s *State) Resize(layout.Rect) tea.Cmd {
	return nil
}

// Show shows the view in place of the open tab.
func (s *State) Show() {
	s.shown = true
}

// Showing reports whether the view shows in place of the open tab. A nil view, as a TUI without
// one leaves it, never shows.
//
// Returns:
//   - bool: whether it shows.
func (s *State) Showing() bool {
	return s != nil && s.shown
}

// Typing reports whether a field of the view has the focus, which the Now playing view never
// has, since it shows no field.
//
// Returns:
//   - bool: always false.
func (s *State) Typing() bool {
	return false
}

// Update follows each playback snapshot: the output an audio output reports is kept, so the
// Output row still names it while nothing plays.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: whether the message was a snapshot.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	followed, ok := msg.(view.PlaybackMsg)
	if !ok {
		return nil, false
	}

	if followed.State.Output.SampleRate > 0 {
		s.Output = followed.State.Output
	}

	return nil, true
}
