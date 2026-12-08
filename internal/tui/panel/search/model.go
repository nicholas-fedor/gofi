// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"context"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/warm"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/search/results"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Asker asks one source for the matches of a query, within the source's own timeout. Its calls
// run outside the update loop.
type Asker interface {
	// Ask asks target for up to limit matches of query of each kind, or of kind alone.
	Ask(ctx context.Context, target search.Participant, query string, kind catalog.Kind, limit int) search.Answer
}

// Lineup is the part of the lineup a search asks and reports to: the sources a search can
// ask, the generation of the lineup's requests, the status the outcome of a search gives a
// source, and each source by key, whose albums and playlists the view plays.
type Lineup interface {
	view.Lineup

	// Participants returns every source as a search participant, in display order.
	Participants() []search.Participant
	// Connection returns the source with key.
	Connection(key string) (source.Connection, bool)
}

// Deps is what the Search view asks outside its runtime.
type Deps struct {
	// Lineup holds the sources a search asks, read at each query.
	Lineup Lineup
	// Asker asks each source, or is nil to ask each source's searcher within the default
	// timeout.
	Asker Asker
	// LoadPlaylist turns a load of a playlist's tracks for a key into a command that runs outside
	// the update loop: items loads them as queue items, and act hands them to the player. The
	// command reports how both went for the source with key in the lineup's generation gen, and
	// names the playlist when its tracks do not load.
	LoadPlaylist view.Loader
	// Kinds declares which kinds of source play videos and which hold tracks their users post.
	// It is nil to declare none.
	Kinds accounts.Declarer
}

// State is the state of the Search view: the query, its scope, each source's answer, the cursor,
// and whether the view shows and its input has focus. One query is a generation. Each change of
// the query or the scope starts a new generation and cancels the last one, so the answers of an
// old query are dropped when they arrive.
//
// It holds no lock, so only the update loop may use it. Its requests run outside the loop and
// hand their answers back as messages for Update.
type State struct {
	// deps is what the view asks and drives.
	deps Deps
	// rt is the player a track's keys drive, how its calls and loads run, and which tracks do
	// not play in full.
	rt *view.Runtime
	// derive returns a context for a new generation, derived from the context the state was
	// made with, and its cancel function.
	derive func() (context.Context, context.CancelFunc)
	// cancel ends the requests of the generation in flight, or is nil when none is.
	cancel context.CancelFunc
	// list is the results of the current query and their cursor, in the scope of the search. A
	// scope that matches no source is kept as given and asks nothing.
	list *results.List
	// query is the search text as typed.
	query string
	// before is the scope a find replaced, which comes back as the find ends.
	before string
	// pending counts the sources of the current generation that have not answered yet.
	pending int
	// gen is the current generation.
	gen uint64
	// kind is the one kind of match a find searches for, or [catalog.KindAll] for a search of every
	// kind.
	kind catalog.Kind
	// shown reports whether the Search view shows in place of the open view.
	shown bool
	// typing reports whether the search input has focus. The results have it otherwise.
	typing bool
}

// Search timing and limits.
const (
	// debounce is how long typing must pause before the search starts.
	debounce = 200 * time.Millisecond
	// allSourcesName names the scope of a search of every source in search.
	allSourcesName = "all sources"
)

// The Search view takes keys, messages and the pointer through the view contract.
var _ view.Search = (*State)(nil)

// The TUI's sources serve the search as the Search view's lineup.
var _ Lineup = (*active.TabSources)(nil)

// New returns the Search view closed, with no query and every source in scope. The contexts of
// its requests derive from the runtime's, so they end when it does.
//
// Parameters:
//   - rt: the context every request derives from, the player a track's keys drive, how its
//     calls and loads run, and which tracks do not play in full.
//   - deps: the sources a search asks and reports to, the asker, how a playlist loads and what
//     each kind of source declares.
//
// Returns:
//   - *State: the view, which asks nothing until a query is typed.
func New(rt *view.Runtime, deps Deps) *State {
	state := &State{
		rt:      rt,
		derive:  func() (context.Context, context.CancelFunc) { return context.WithCancel(rt.Ctx) },
		cancel:  nil,
		deps:    deps,
		query:   "",
		before:  "",
		kind:    catalog.KindAll,
		list:    nil,
		pending: 0,
		gen:     0,
		shown:   false,
		typing:  false,
	}

	state.list = results.New(state.availability, deps.Kinds)

	return state
}

// Close ends the search and hides the view. It cancels the requests in flight and clears the
// query, so answers that arrive later are dropped and the view opens empty next time. It also
// ends a find, and the scope the find replaced comes back.
func (s *State) Close() {
	s.stop(s.endFind())
	s.Hide()
}

// FocusInput gives the focus to the search input.
func (s *State) FocusInput() {
	s.typing = true
}

// Help returns a group with no entries. The help overlay then lists only the global groups over
// the view.
//
// Returns:
//   - keymap.Group: the empty group.
func (s *State) Help() keymap.Group {
	return keymap.Group{Title: "", Entries: nil}
}

// Hide hides the view without ending the search, so its results can show again.
func (s *State) Hide() {
	s.shown, s.typing = false, false
}

// Open shows the view with the input in focus.
//
// Returns:
//   - tea.Cmd: nil, as opening asks nothing.
func (s *State) Open() tea.Cmd {
	s.shown, s.typing = true, true
	s.list.Follow()

	return nil
}

// Resize fits the view to the panel. The results are cut and scrolled by how many lines are
// inside the panel's border.
//
// Parameters:
//   - area: the panel, border included.
//
// Returns:
//   - tea.Cmd: nil, as fitting asks nothing.
func (s *State) Resize(area layout.Rect) tea.Cmd {
	s.list.Fit(max(area.Height-style.BorderCells, 0))

	return nil
}

// Resume shows again the results the search still has, with the results in focus.
func (s *State) Resume() {
	s.shown, s.typing = true, false
	s.list.Follow()
}

// Warms returns what the warms follow while the Search view shows, which is the track under the
// cursor.
//
// The cursor on an artist, an album or a playlist, or no row at all, warms nothing.
//
// Returns:
//   - warm.Shown: the track as the row to warm.
func (s *State) Warms() warm.Shown {
	shown := warm.Shown{Row: warm.Target{}, Opened: warm.Target{}, First: warm.Target{}, Loaded: false}

	if track, ok := s.list.FocusedTrack(); ok {
		shown.Row = warm.Target{Source: track.Source, Ref: track.Ref}
	}

	return shown
}

// availability returns how much of a track its source lets gofi play.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - catalog.Availability: what Gone reports, or [catalog.Available] with no check.
func (s *State) availability(track *catalog.Track) catalog.Availability {
	if s.rt.Gone == nil {
		return catalog.Available
	}

	return s.rt.Gone(track.Source, track.Ref)
}

// gone reports whether a track does not play in full, so enter and a leave it.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - bool: whether its source holds it back.
func (s *State) gone(track *catalog.Track) bool {
	return s.availability(track) != catalog.Available
}

// members returns the sources a search can ask, as the lineup holds them now: Local first,
// then the rest by name.
//
// Returns:
//   - []search.Participant: the sources, in a new slice.
func (s *State) members() []search.Participant {
	members := slices.Clone(s.deps.Lineup.Participants())
	slices.SortStableFunc(members, search.Compare)

	return members
}
