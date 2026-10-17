// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// albumLoader loads the tracks of an album of a source and hands them to an action outside the
// update loop, as [Model.loadAlbum] does, reporting how it went as a tracksMsg.
type albumLoader func(src *Source, ref string, fn albumAction) tea.Cmd

// sourceTracker is the part of the source set the Tracks view lists from: the active source,
// the generation of its requests, and the status the outcome of a request gives a source.
type sourceTracker interface {
	// active returns the active source, and false when there is none.
	active() (Source, bool)
	// generation returns the context and number of the current generation.
	generation() (context.Context, uint64)
	// report sets the status of a source from the outcome of a call made in a generation.
	report(gen uint64, key string, err error)
	// tallied records how many of a kind a source lists, once a listing of them has told.
	tallied(key string, kind countKind, total int)
}

// trackState is the state of the Tracks view: the tracks of the active source that have
// loaded, the cursor and the scroll position. It lists one source under one generation of the
// source set. Opening the view, or a key press in it, follows a new active source or generation
// by emptying the list, so the pages of an old listing never land in it.
//
// It holds no lock, so only the update loop may use it. The pages load outside the loop under
// the generation's context and come back as trackPageMsg.
type trackState struct {
	// down is why the source could not be connected, or nil.
	down error
	// lineup holds the active source and the generation of its requests.
	lineup sourceTracker
	// lister lists the source's tracks, or is nil when the source lists none.
	lister sources.TrackBrowser
	// ctrl receives the play and add commands.
	ctrl queuer
	// call turns a controller call into a command that reports its failure as an errMsg.
	call callFunc
	// album loads the album of the track under the cursor, which A adds to the queue.
	album albumLoader
	// log receives the failures to load a page.
	log *zerolog.Logger
	// tracks holds the tracks that have loaded, in the source's order.
	tracks *paging.Window[sources.Track]
	// favs are the favorites, which Favorites only lists the source's tracks from, or nil.
	favs *favorites.Library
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

// trackPageMsg delivers one page of a source's tracks, or why it could not be loaded.
type trackPageMsg struct {
	// err is why the page could not be loaded, or nil.
	err error
	// key is the key of the source the page was asked of.
	key string
	// page is the page the source returned.
	page sources.Page[sources.Track]
	// index is the index of the page in the listing.
	index int
	// gen is the generation of the source set the page was asked for in.
	gen uint64
}

// The source set holds what the Tracks view lists.
var _ sourceTracker = (*sourceSet)(nil)

// newTrackState returns a Tracks view that lists no source until it is opened.
//
// Parameters:
//   - lineup: the source set, whose active source the view lists.
//   - ctrl: the controller enter and a drive.
//   - call: turns a controller call into a command, such as [Model.call].
//   - album: loads the album A adds, such as [Model.loadAlbum].
//   - log: receives the failures to load a page.
//
// Returns:
//   - *trackState: the view.
func newTrackState(
	lineup sourceTracker, ctrl queuer, call callFunc, album albumLoader, log *zerolog.Logger,
) *trackState {
	return &trackState{
		down:      nil,
		lineup:    lineup,
		lister:    nil,
		ctrl:      ctrl,
		call:      call,
		album:     album,
		log:       log,
		tracks:    paging.NewWindow[sources.Track](paging.DefaultPageSize),
		sourceKey: "",
		source:    "",
		pos:       paging.Position{Cursor: 0, Offset: 0},
		rows:      0,
		gen:       0,
		favs:      nil,
		favorites: false,
	}
}

// ask returns the command that asks the source for one page of its tracks.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - index: the index of the page, which the answer carries.
//
// Returns:
//   - tea.Cmd: the command, which delivers a trackPageMsg.
func (s *trackState) ask(ctx context.Context, index int) tea.Cmd {
	gen, key, lister := s.gen, s.sourceKey, s.lister
	query := sources.ListQuery{Offset: index * s.tracks.Size(), Limit: s.tracks.Size()}

	return func() tea.Msg {
		page, err := lister.Tracks(ctx, query)
		if err != nil {
			err = fmt.Errorf("load tracks: %w", err)
		}

		return trackPageMsg{err: err, key: key, page: page, index: index, gen: gen}
	}
}

// follow keeps the cursor within the tracks known so far and scrolls the list to show it.
func (s *trackState) follow() {
	length, _ := s.tracks.Length()

	s.pos.Cursor = max(min(s.pos.Cursor, length-1), 0)
	s.pos.Offset = paging.Scrolled(s.pos.Offset, s.pos.Cursor, s.rows, s.tracks.Bound())
}

// land takes in a page of tracks and asks for the pages still missing. A stale page is dropped.
// The outcome of a page that counts sets the source's status, and once the total of every track
// the source lists is known, it is the source's track count, which the favorites alone never
// are. A source that turns out to list no tracks, such as a plain Subsonic server answering
// [errors.ErrUnsupported], shows the note that says so rather than a failure. Any other failure
// shows where it happened, and is logged unless the request was canceled.
//
// Parameters:
//   - msg: the page, or why it could not be loaded.
//
// Returns:
//   - tea.Cmd: the commands for the pages still missing, or nil.
func (s *trackState) land(msg *trackPageMsg) tea.Cmd {
	if s.stale(msg) {
		return nil
	}

	s.lineup.report(msg.gen, msg.key, msg.err)

	switch {
	case errors.Is(msg.err, errors.ErrUnsupported):
		s.lister = nil
		s.tracks.Reset()
		s.follow()

		return nil
	case msg.err != nil:
		if !errors.Is(msg.err, context.Canceled) {
			s.log.Warn().Err(msg.err).Str("source", msg.key).Msg("could not load tracks")
		}

		s.tracks.Fail(msg.index, msg.err)

		return nil
	default:
		s.tracks.Store(msg.index, msg.page)
		s.follow()

		if total, more := s.tracks.Length(); !more && !s.favorites {
			s.lineup.tallied(msg.key, kindTracks, total)
		}

		return s.load()
	}
}

// load asks the source for the pages missing around the cursor, under the current generation.
//
// Returns:
//   - tea.Cmd: one command per missing page, or nil when none is missing, the source lists no
//     tracks, or the listing belongs to an older generation, which the next open or key press
//     replaces.
func (s *trackState) load() tea.Cmd {
	ctx, gen := s.lineup.generation()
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

// open lists the active source when the Tracks view opens, or after the source changes or is
// refreshed while it shows, and asks for the pages the list shows. The source and generation
// the view lists already keep what has loaded and where the cursor is.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
func (s *trackState) open() tea.Cmd {
	s.sync()

	return s.load()
}

// resize takes how many rows the list shows, keeps the cursor in view and asks for the tracks
// the larger list may now show. It never starts a listing: before the view opens, and after
// the source changes until it opens again, it asks for nothing.
//
// Parameters:
//   - rows: how many rows fit in the panel, such as [listRows] gives.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
func (s *trackState) resize(rows int) tea.Cmd {
	s.rows = max(rows, 0)
	s.follow()

	return s.load()
}

// stale reports whether a page belongs to a listing other than the one the view shows: another
// source, or an older generation than the current one.
//
// Parameters:
//   - msg: the page.
//
// Returns:
//   - bool: true for a page to drop, and for any page while the source lists no tracks.
func (s *trackState) stale(msg *trackPageMsg) bool {
	_, gen := s.lineup.generation()

	return s.lister == nil || msg.gen != gen || msg.gen != s.gen || msg.key != s.sourceKey
}

// sync makes the view list the active source under the current generation. A new source or
// generation empties the list and starts it from the first track. A source that could not be
// connected shows the failure, and one whose browser is no [sources.TrackBrowser] shows the
// note that it lists no tracks. While Favorites only lists them, the favorites list the source's
// favorite tracks in its place.
//
// Returns:
//   - bool: whether the view lists a new source or generation. The one it lists already, and a
//     source set that holds no source, change nothing.
func (s *trackState) sync() bool {
	src, ok := s.lineup.active()
	_, gen := s.lineup.generation()

	if !ok || (gen == s.gen && src.Key == s.sourceKey) {
		return false
	}

	lister, lists := src.Browser.(sources.TrackBrowser)
	if s.favorites && s.favs != nil {
		lister, lists = favoriteTracks{lib: s.favs, key: src.Key}, true
	}

	s.gen, s.sourceKey, s.source, s.down, s.lister = gen, src.Key, src.Name, src.Err, nil
	if lists && src.Err == nil {
		s.lister = lister
	}

	s.tracks.Reset()

	s.pos = paging.Position{Cursor: 0, Offset: 0}

	return true
}
