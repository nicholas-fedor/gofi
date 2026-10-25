// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
)

// Asker asks one source for the matches of a query, within the source's own timeout. Its calls
// run outside the update loop.
type Asker interface {
	// Ask asks target for up to limit matches of each kind of match of query.
	Ask(ctx context.Context, target search.Participant, query string, limit int) search.Answer
}

// Lineup is the part of the source set a search asks and reports to: the sources a search can
// ask, the generation of the set's requests, and the status the outcome of a search gives a
// source.
type Lineup interface {
	// Participants returns every source as a search participant, in any order.
	Participants() []search.Participant
	// Generation returns the context and number of the current generation.
	Generation() (context.Context, uint64)
	// Report sets the status of a source from the outcome of a call made in a generation.
	Report(gen uint64, key string, err error)
}

// Controls is the part of the playback controller the Search view's keys drive.
type Controls interface {
	// Play replaces the queue with items and plays the one at start.
	Play(ctx context.Context, items []playback.Item, start int) error
	// Add appends items to the queue.
	Add(ctx context.Context, items []playback.Item) error
}

// Deps is what the Search view asks and drives outside itself.
type Deps struct {
	// Lineup holds the sources a search asks, read at each query.
	Lineup Lineup
	// Asker asks each source.
	Asker Asker
	// Ctrl receives the play and add commands of a track.
	Ctrl Controls
	// Gone reports how much of a track its source lets gofi play, or is nil when every track
	// plays in full.
	Gone func(key, ref string) media.Availability
	// Call turns a controller call into a command that runs outside the update loop and reports
	// its failure.
	Call func(fn func(ctx context.Context) error) tea.Cmd
	// Log receives the failures of the searches.
	Log *zerolog.Logger
}

// groupStatus is where one source's part of a search stands.
type groupStatus int

// sourceGroup is one source's slot in the results of a search.
type sourceGroup struct {
	// err is why the source gave no matches, for statusTimedOut and statusFailed.
	err error
	// source is the source the group shows.
	source search.Participant
	// results are the source's matches, for statusDone.
	results media.Results
	// took is how long the source took to answer, for statusDone.
	took time.Duration
	// status is where the source's part of the search stands.
	status groupStatus
}

// State is the state of the Search view: the query, its scope, each source's answer, the cursor,
// and whether the view shows and its input has focus. One query is a generation. Each change of
// the query or the scope starts a new generation and cancels the last one, so the answers of an
// old query are dropped when they arrive.
//
// It holds no lock, so only the update loop may use it. Its requests run outside the loop and
// hand their answers back as messages for Update.
type State struct {
	// derive returns a context for a new generation, derived from the context the state was
	// made with, and its cancel function.
	derive func() (context.Context, context.CancelFunc)
	// cancel ends the requests of the generation in flight, or is nil when none is.
	cancel context.CancelFunc
	// deps is what the view asks and drives.
	deps Deps
	// query is the search text as typed.
	query string
	// scope is the Key of the one source to search, or "" for every source in search. A scope
	// that matches no source is kept as given and asks nothing.
	scope string
	// before is the scope a find replaced, which comes back as the find ends.
	before string
	// groups are the slots of the current query, in the order of the members.
	groups []sourceGroup
	// cursor is the result under the cursor.
	cursor rowKey
	// offset is the first line shown when the results scroll.
	offset int
	// rows is how many lines fit inside the panel, or 0 when not known yet.
	rows int
	// pending counts the sources of the current generation that have not answered yet.
	pending int
	// gen is the current generation.
	gen uint64
	// kind is the one kind of match a find asks for, or [search.KindAll] for a search of every
	// kind.
	kind search.Kind
	// shown reports whether the Search view shows in place of the open view.
	shown bool
	// typing reports whether the search input has focus, rather than the results.
	typing bool
}

// Group statuses.
const (
	// statusSearching waits for the source's answer.
	statusSearching groupStatus = iota + 1
	// statusDone holds the source's matches.
	statusDone
	// statusTimedOut marks a source that did not answer within its timeout.
	statusTimedOut
	// statusFailed marks a source whose search failed.
	statusFailed
	// statusOut marks a source that is not in search, which a search of every source skips.
	statusOut
)

// Search timing and limits.
const (
	// debounce is how long typing must pause before the search starts.
	debounce = 200 * time.Millisecond
	// limitAll is the most matches of each kind asked of each source when every source is
	// searched. The view shows fewer.
	limitAll = 10
	// limitOne is the most matches of each kind asked of the one source in scope.
	limitOne = 50
	// allSourcesName names the scope of a search of every source in search.
	allSourcesName = "all sources"
)

// New returns the Search view closed, with no query and every source in scope. The contexts of
// its requests derive from ctx, so they end when ctx does.
//
// Parameters:
//   - ctx: the context every request derives from.
//   - deps: the sources a search asks and reports to, the asker, the controller a track's keys
//     drive, the check of the tracks that do not play in full, how controller calls run, and
//     where the failures of the searches go.
//
// Returns:
//   - *State: the view, which asks nothing until a query is typed.
func New(ctx context.Context, deps Deps) *State {
	return &State{
		derive:  func() (context.Context, context.CancelFunc) { return context.WithCancel(ctx) },
		cancel:  nil,
		deps:    deps,
		query:   "",
		scope:   "",
		before:  "",
		kind:    search.KindAll,
		cursor:  rowKey{key: "", kind: 0, index: 0},
		groups:  nil,
		offset:  0,
		rows:    0,
		pending: 0,
		gen:     0,
		shown:   false,
		typing:  false,
	}
}

// Close ends the search and hides the view: it cancels the requests in flight and clears the
// query, so answers that arrive later are dropped and the view opens empty next time, and it ends
// a find. The scope a find replaced comes back.
func (s *State) Close() {
	s.stop()
	s.endFind()
	s.Hide()
}

// FocusInput gives the focus to the search input.
func (s *State) FocusInput() {
	s.typing = true
}

// Hide hides the view without ending the search, so its results can show again.
func (s *State) Hide() {
	s.shown, s.typing = false, false
}

// Open shows the view with the input in focus.
//
// Parameters:
//   - rows: the inside height of the panel.
func (s *State) Open(rows int) {
	s.shown, s.typing = true, true
	s.Resize(rows)
}

// Resize sets how many lines fit inside the panel, which decides how the results are cut and
// scrolled. The view lays out with the panel it draws, so callers set the same height here.
//
// Parameters:
//   - rows: the inside height of the panel.
func (s *State) Resize(rows int) {
	s.rows = rows
	s.follow()
}

// Resume shows the results the search still holds again, with the results in focus.
//
// Parameters:
//   - rows: the inside height of the panel.
func (s *State) Resume(rows int) {
	s.shown, s.typing = true, false
	s.Resize(rows)
}

// availability returns how much of a track its source lets gofi play.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - media.Availability: what Gone reports, or [media.Available] with no check.
func (s *State) availability(track *media.Track) media.Availability {
	if s.deps.Gone == nil {
		return media.Available
	}

	return s.deps.Gone(track.Source, track.Ref)
}

// gone reports whether a track does not play in full, so enter and a leave it.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - bool: whether its source holds it back.
func (s *State) gone(track *media.Track) bool {
	return s.availability(track) != media.Available
}

// members returns the sources a search can ask, as the source set holds them now: Local first,
// then the rest by name.
//
// Returns:
//   - []search.Participant: the sources, in a new slice.
func (s *State) members() []search.Participant {
	members := slices.Clone(s.deps.Lineup.Participants())
	slices.SortStableFunc(members, compareParticipants)

	return members
}

// compareParticipants orders sources as the design does: Local first, then by name.
//
// Parameters:
//   - left: one source.
//   - right: the other source.
//
// Returns:
//   - int: a negative number when left comes first, a positive one when right does, and 0
//     otherwise.
func compareParticipants(left, right search.Participant) int {
	return cmp.Or(
		cmp.Compare(localRank(left), localRank(right)),
		strings.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name)),
		strings.Compare(left.Key, right.Key),
	)
}

// localRank ranks Local before every other source.
//
// Parameters:
//   - member: the source.
//
// Returns:
//   - int: 0 for Local and 1 for any other source.
func localRank(member search.Participant) int {
	if member.Key == sources.LocalKey {
		return 0
	}

	return 1
}
