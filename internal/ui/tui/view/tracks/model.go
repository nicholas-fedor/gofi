// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	"context"
	"fmt"
	"iter"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// Source is a source the Tracks view lists: its key, its display name, its browser, and why it
// could not be connected.
type Source struct {
	// Browser lists the source's albums.
	Browser source.Browser
	// Tracks lists the source's tracks, or is nil for a source that cannot.
	Tracks source.TrackBrowser
	// Err is why the source could not be connected, or nil.
	Err error
	// Key is the source's key, such as "local".
	Key string
	// Name is the source's display name, such as "Local".
	Name string
}

// Lineup is the part of the source set the Tracks view lists under: the generation of the
// active source's requests, and the status and the counts the outcome of a request gives a
// source.
type Lineup interface {
	// Generation returns the context and number of the current generation.
	Generation() (context.Context, uint64)
	// Report sets the status of a source from the outcome of a call made in a generation.
	Report(gen uint64, key string, err error)
	// Tallied records how many tracks a source lists, once a listing of them has told.
	Tallied(key string, total int)
}

// Controls is the part of the playback controller the Tracks view's keys drive.
type Controls interface {
	// Play replaces the queue with items and plays the one at start.
	Play(ctx context.Context, items []playback.Item, start int) error
	// Add appends items to the queue.
	Add(ctx context.Context, items []playback.Item) error
}

// Deps is what the Tracks view lists from and drives outside itself.
type Deps struct {
	// Lineup holds the generation of the active source's requests.
	Lineup Lineup
	// Ctrl receives the play and add commands.
	Ctrl Controls
	// Favorites returns what lists the favorite tracks of the source with key, for Favorites
	// only, or is nil while gofi keeps no favorites.
	Favorites func(key string) source.TrackBrowser
	// Call turns a controller call into a command that runs outside the update loop and reports
	// its failure.
	Call func(fn func(ctx context.Context) error) tea.Cmd
	// Load turns a load of what a key acts on into a command that runs outside the update loop:
	// items loads the tracks as queue items, and act hands them to the controller. The command
	// reports how both went for the source with key in generation gen, so the outcome sets the
	// source's status.
	Load func(
		key string, gen uint64, items func(ctx context.Context) ([]playback.Item, error),
		act func(ctx context.Context, items []playback.Item) error,
	) tea.Cmd
	// Log receives the failures to load a page.
	Log *zerolog.Logger
}

// State is the state of the Tracks view: the tracks of the active source that have loaded, the
// cursor and the scroll position. It lists one source under one generation of the source set.
// Opening the view, or a key press in it, follows a new active source or generation by emptying
// the list, so the pages of an old listing never land in it.
//
// It holds no lock, so only the update loop may use it. The pages load outside the loop under
// the generation's context and come back as pageMsg.
type State struct {
	// deps is what the view lists from and drives.
	deps Deps
	// down is why the source could not be connected, or nil.
	down error
	// lister lists the source's tracks, or is nil when the source lists none.
	lister source.TrackBrowser
	// tracks holds the tracks that have loaded, in the source's order.
	tracks *paging.Window[media.Track]
	// sourceKey is the key of the source the view lists, or "" before the view lists any.
	sourceKey string
	// source is the display name of the source the view lists, such as "Local".
	source string
	// pos is the cursor and the first visible row.
	pos paging.Position
	// rows is how many rows the list shows at once, or 0 before the first resize.
	rows int
	// gen is the generation of the source set the listing belongs to, or 0 before the view
	// lists any source.
	gen uint64
	// favorites reports whether the view lists the source's favorite tracks alone.
	favorites bool
}

// New returns a Tracks view that lists no source until it is opened.
//
// Parameters:
//   - deps: the source set, whose active source the view lists, the controller enter and a
//     drive, the favorites Favorites only lists, how its calls and loads run, and where the
//     failures to load go.
//
// Returns:
//   - *State: the view.
func New(deps Deps) *State {
	return &State{
		deps:      deps,
		down:      nil,
		lister:    nil,
		tracks:    paging.NewWindow[media.Track](paging.DefaultPageSize),
		sourceKey: "",
		source:    "",
		pos:       paging.Position{Cursor: 0, Offset: 0},
		rows:      0,
		gen:       0,
		favorites: false,
	}
}

// Cursor returns where the cursor is in the listing.
//
// Returns:
//   - int: the cursor's row.
func (s *State) Cursor() int {
	return s.pos.Cursor
}

// FavoritesOnly reports whether the view lists the source's favorite tracks alone.
//
// Returns:
//   - bool: whether Favorites only is chosen.
func (s *State) FavoritesOnly() bool {
	return s.favorites
}

// Focused returns the track under the cursor.
//
// Returns:
//   - media.Track: the track.
//   - bool: whether the cursor is on a loaded track.
func (s *State) Focused() (media.Track, bool) {
	return s.tracks.Row(s.pos.Cursor)
}

// ListEvery lists every track of the source again, from the top, in place of its favorites.
//
// Parameters:
//   - src: the active source, or nil when there is none.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil when the view lists every track already.
func (s *State) ListEvery(src *Source) tea.Cmd {
	if !s.favorites {
		return nil
	}

	// A listing of no generation is listed again at once, from the source's first track.
	s.favorites, s.gen = false, 0

	return s.Open(src)
}

// ListFavorites lists the source's favorite tracks alone, from the top.
//
// Parameters:
//   - src: the active source, or nil when there is none.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil when the view lists them already or gofi
//     keeps no favorites.
func (s *State) ListFavorites(src *Source) tea.Cmd {
	if s.favorites || s.deps.Favorites == nil {
		return nil
	}

	s.favorites, s.gen = true, 0

	return s.Open(src)
}

// Open lists the active source when the Tracks view opens, or after the source changes or is
// refreshed while it shows, and asks for the pages the list shows. The source and generation
// the view lists already keep what has loaded and where the cursor is.
//
// Parameters:
//   - src: the active source, or nil when there is none.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
func (s *State) Open(src *Source) tea.Cmd {
	s.sync(src)

	return s.load()
}

// Resize takes how many rows the list shows, keeps the cursor in view and asks for the tracks
// the larger list may now show. It never starts a listing: before the view opens, and after
// the source changes until it opens again, it asks for nothing.
//
// Parameters:
//   - rows: how many rows fit in the panel, below the table's header.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
func (s *State) Resize(rows int) tea.Cmd {
	s.rows = max(rows, 0)
	s.follow()

	return s.load()
}

// Source returns the display name of the source the view lists, such as "Local".
//
// Returns:
//   - string: the name, or "" before the view lists any.
func (s *State) Source() string {
	return s.source
}

// Tracks returns the tracks that have loaded.
//
// Returns:
//   - [iter.Seq][media.Track]: the tracks, in the source's order.
func (s *State) Tracks() iter.Seq[media.Track] {
	return s.tracks.All()
}

// ask returns the command that asks the source for one page of its tracks.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - index: the index of the page, which the answer carries.
//
// Returns:
//   - tea.Cmd: the command, which delivers a pageMsg.
func (s *State) ask(ctx context.Context, index int) tea.Cmd {
	gen, key, lister := s.gen, s.sourceKey, s.lister
	query := media.ListQuery{Offset: index * s.tracks.Size(), Limit: s.tracks.Size()}

	return func() tea.Msg {
		page, err := lister.Tracks(ctx, query)
		if err != nil {
			err = fmt.Errorf("load tracks: %w", err)
		}

		return pageMsg{err: err, key: key, page: page, index: index, gen: gen}
	}
}

// follow keeps the cursor within the tracks known so far and scrolls the list to show it.
func (s *State) follow() {
	length, _ := s.tracks.Length()

	s.pos.Cursor = max(min(s.pos.Cursor, length-1), 0)
	s.pos.Offset = paging.Scrolled(s.pos.Offset, s.pos.Cursor, s.rows, s.tracks.Bound())
}

// load asks the source for the pages missing around the cursor, under the current generation.
//
// Returns:
//   - tea.Cmd: one command per missing page, or nil when none is missing, the source lists no
//     tracks, or the listing belongs to an older generation, which the next open or key press
//     replaces.
func (s *State) load() tea.Cmd {
	ctx, gen := s.deps.Lineup.Generation()
	if s.lister == nil || gen != s.gen {
		return nil
	}

	pages := s.tracks.Missing(s.pos.Cursor, s.rows)

	cmds := make([]tea.Cmd, 0, len(pages))
	for _, index := range pages {
		cmds = append(cmds, s.ask(ctx, index))
	}

	return tea.Batch(cmds...)
}

// stale reports whether a page belongs to a listing other than the one the view shows: another
// source, or an older generation than the current one.
//
// Parameters:
//   - msg: the page.
//
// Returns:
//   - bool: true for a page to drop, and for any page while the source lists no tracks.
func (s *State) stale(msg *pageMsg) bool {
	_, gen := s.deps.Lineup.Generation()

	return s.lister == nil || msg.gen != gen || msg.gen != s.gen || msg.key != s.sourceKey
}

// sync makes the view list the active source under the current generation. A new source or
// generation empties the list and starts it from the first track. A source that could not be
// connected shows the failure, and one whose browser is no [source.TrackBrowser] shows the
// note that it lists no tracks. While Favorites only lists them, the favorites list the source's
// favorite tracks in its place.
//
// Parameters:
//   - src: the active source, or nil when there is none.
//
// Returns:
//   - bool: whether the view lists a new source or generation. The one it lists already, and no
//     source, change nothing.
func (s *State) sync(src *Source) bool {
	_, gen := s.deps.Lineup.Generation()

	if src == nil || (gen == s.gen && src.Key == s.sourceKey) {
		return false
	}

	lister, lists := src.Tracks, src.Tracks != nil
	if s.favorites && s.deps.Favorites != nil {
		lister, lists = s.deps.Favorites(src.Key), true
	}

	s.gen, s.sourceKey, s.source, s.down, s.lister = gen, src.Key, src.Name, src.Err, nil
	if lists && src.Err == nil {
		s.lister = lister
	}

	s.tracks.Reset()

	s.pos = paging.Position{Cursor: 0, Offset: 0}

	return true
}
