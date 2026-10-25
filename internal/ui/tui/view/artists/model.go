// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// Pane is one column of the Artists view.
type Pane int

// pick is the row of a column whose listing the next column shows, such as the artist
// whose albums the Albums column lists, with the requests made for it. Each pick counts as a
// new one, so the answers to the requests of an earlier pick can be dropped, even when it picked
// the same row.
type pick struct {
	// ctx bounds the requests made for the pick, or is nil before the first pick. It ends when
	// another pick or a drop replaces the pick.
	ctx context.Context //nolint:containedctx // The requests for one pick stop together when the next one starts.
	// cancel ends ctx, or is nil while nothing is picked.
	cancel context.CancelFunc
	// ref is the Ref of the picked row, or "" while nothing is picked.
	ref string
	// seq counts the picks and drops, which the answers carry.
	seq uint64
}

// Source is a source the Artists view lists: its key, its display name and its browser.
type Source struct {
	// Browser lists the source's albums and their tracks, and its artists when it is a
	// [sources.ArtistBrowser].
	Browser sources.Browser
	// Key is the source's key, such as "local".
	Key string
	// Name is the source's display name, such as "Local".
	Name string
}

// Lineup is the part of the source set the Artists view lists under: the generation of the
// active source's requests, and the status and the counts the outcome of a request gives a
// source.
type Lineup interface {
	// Generation returns the context and number of the current generation.
	Generation() (context.Context, uint64)
	// Report sets the status of a source from the outcome of a call made in a generation.
	Report(gen uint64, key string, err error)
	// Tallied records how many artists a source lists, once a listing of them has told.
	Tallied(key string, total int)
}

// Controls is the part of the playback controller the Artists view's keys drive.
type Controls interface {
	// Play replaces the queue with items and plays the one at start.
	Play(ctx context.Context, items []playback.Item, start int) error
	// Add appends items to the queue.
	Add(ctx context.Context, items []playback.Item) error
}

// Deps is what the Artists view lists from and drives outside itself.
type Deps struct {
	// Lineup holds the sources, which one is active, and the generation of its requests.
	Lineup Lineup
	// Ctrl receives the playback commands.
	Ctrl Controls
	// Order returns the order of one artist's albums, which the Albums column lists in, as the
	// Albums tab's sort menu keeps it.
	Order func() media.AlbumSort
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
	// Log receives the failures to load.
	Log *zerolog.Logger
}

// State is the state of the Artists view: the artists of the active source, the albums of the
// artist under the artist cursor, and the tracks of the album under the album cursor. The
// artists load page by page under the source set's generation. The albums and the tracks follow
// the cursors, each under a pick of its own, so moving a cursor cancels what the move leaves
// behind without touching the generation.
//
// It holds no lock, so only the update loop may use it.
type State struct {
	// deps is what the view lists from and drives.
	deps Deps
	// browser is the browser of the listed source, or nil before the view first opens.
	browser sources.Browser
	// lister lists the artists of the listed source, or is nil when the source cannot.
	lister sources.ArtistBrowser
	// tracksErr is why the picked album's tracks could not be loaded, or nil.
	tracksErr error
	// artists holds the artists of the listed source that have loaded, sorted by name.
	artists *paging.Window[media.Artist]
	// albums holds the albums of the picked artist that have loaded.
	albums *paging.Window[media.Album]
	// artist is the artist whose albums the Albums column lists.
	artist pick
	// album is the album whose tracks the Tracks column lists.
	album pick
	// sourceKey is the key of the listed source, or "" before the view first opens.
	sourceKey string
	// source is the display name of the listed source, such as "Local".
	source string
	// tracks holds the tracks of the picked album, in disc and track order.
	tracks []media.Track
	// artistList is the cursor and scroll position of the Artists column.
	artistList paging.Position
	// albumList is the cursor and scroll position of the Albums column.
	albumList paging.Position
	// trackList is the cursor and scroll position of the Tracks column.
	trackList paging.Position
	// gen is the generation of the source set the listing belongs to, or 0 before the view
	// first opens.
	gen uint64
	// rows is how many list rows each column shows.
	rows int
	// focus is the column the keys move in.
	focus Pane
	// tracksDone reports whether the picked album's tracks have loaded or failed.
	tracksDone bool
}

// The columns of the Artists view, left to right.
const (
	// PaneArtists lists the artists of the source.
	PaneArtists Pane = iota + 1
	// PaneAlbums lists the albums of the artist under the artist cursor.
	PaneAlbums
	// PaneTracks lists the tracks of the album under the album cursor.
	PaneTracks
)

// New returns the Artists view with nothing listed. The first open lists the active source.
//
// Parameters:
//   - deps: the sources, which say which one is active and the generation of its requests, the
//     order of one artist's albums, the controller the play and add keys drive, how its calls
//     and loads run, and where the failures to load go.
//
// Returns:
//   - *State: the view, with the Artists column in focus.
func New(deps Deps) *State {
	return &State{
		deps: deps, browser: nil, lister: nil, tracksErr: nil,
		artists: paging.NewWindow[media.Artist](paging.DefaultPageSize),
		albums:  paging.NewWindow[media.Album](paging.DefaultPageSize), sourceKey: "", source: "", tracks: nil,
		artist: pick{ctx: nil, cancel: nil, ref: "", seq: 0}, artistList: paging.Position{Cursor: 0, Offset: 0},
		album: pick{ctx: nil, cancel: nil, ref: "", seq: 0}, albumList: paging.Position{Cursor: 0, Offset: 0},
		trackList: paging.Position{Cursor: 0, Offset: 0}, gen: 0, rows: 0, focus: PaneArtists, tracksDone: false,
	}
}

// Crumbs returns the breadcrumb after the app name: the view, then the artist under the
// artist cursor once it has loaded.
//
// Returns:
//   - []string: the parts of the breadcrumb, the last one being the current place.
func (s *State) Crumbs() []string {
	artist, ok := s.artists.Row(s.artistList.Cursor)
	if !ok || artist.Name == "" {
		return []string{Title}
	}

	return []string{Title, artist.Name}
}

// Open lists the active source. A listing from another source or an older generation, such as
// one from before a source switch or a refresh, is dropped first, with the cursors back at the
// top and the Artists column in focus. Otherwise the listing stays as it is.
//
// Parameters:
//   - src: the active source, or nil when there is none, which lists nothing.
//
// Returns:
//   - tea.Cmd: the commands for the pages of artists missing around the cursor, or nil.
func (s *State) Open(src *Source) tea.Cmd {
	if src == nil {
		return nil
	}

	if _, gen := s.deps.Lineup.Generation(); gen != s.gen || src.Key != s.sourceKey {
		s.reset(src, gen)
	}

	return s.loadArtists()
}

// Resize takes how many list rows each column shows, keeps the cursors in view, and asks for
// the pages the taller columns may now show.
//
// Parameters:
//   - rows: the list rows of each column, as Rows gives them.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
func (s *State) Resize(rows int) tea.Cmd {
	s.rows = max(rows, 0)

	for _, pane := range []Pane{PaneArtists, PaneAlbums, PaneTracks} {
		pos := s.positionOf(pane)

		pos.Offset = paging.Scrolled(pos.Offset, pos.Cursor, s.rows, s.count(pane))
	}

	return tea.Batch(s.loadArtists(), s.loadAlbums())
}

// clearTracks empties the Tracks column for a new album pick.
func (s *State) clearTracks() {
	s.tracks, s.tracksErr, s.tracksDone = nil, nil, false
	s.trackList = paging.Position{Cursor: 0, Offset: 0}
}

// count returns how many rows a column scrolls through, as bound gives them for a listing.
//
// Parameters:
//   - pane: the column.
//
// Returns:
//   - int: the rows.
func (s *State) count(pane Pane) int {
	switch pane {
	case PaneArtists:
		return s.artists.Bound()
	case PaneAlbums:
		return s.albums.Bound()
	default:
		return len(s.tracks)
	}
}

// live reports whether an answer belongs to the listing the view shows, which must still be
// the source set's current generation.
//
// Parameters:
//   - gen: the generation the answer was asked for in.
//   - key: the key of the source the answer came from.
//
// Returns:
//   - bool: whether the answer counts.
func (s *State) live(gen uint64, key string) bool {
	if _, current := s.deps.Lineup.Generation(); s.gen != current {
		return false
	}

	return gen == s.gen && key == s.sourceKey
}

// position returns the cursor and scroll position of a column.
//
// Parameters:
//   - pane: the column.
//
// Returns:
//   - paging.Position: the cursor and scroll position.
func (s *State) position(pane Pane) paging.Position {
	switch pane {
	case PaneArtists:
		return s.artistList
	case PaneAlbums:
		return s.albumList
	default:
		return s.trackList
	}
}

// positionOf returns the cursor and scroll position of a column, for changing them.
//
// Parameters:
//   - pane: the column.
//
// Returns:
//   - *paging.Position: the column's cursor and scroll position.
func (s *State) positionOf(pane Pane) *paging.Position {
	switch pane {
	case PaneArtists:
		return &s.artistList
	case PaneAlbums:
		return &s.albumList
	default:
		return &s.trackList
	}
}

// reset drops the listing and lists src from the top in generation gen, with the Artists
// column in focus. The picks are dropped, which cancels their requests.
//
// Parameters:
//   - src: the source to list.
//   - gen: the source set's generation.
func (s *State) reset(src *Source, gen uint64) {
	s.artist.drop()
	s.album.drop()
	s.artists.Reset()
	s.albums.Reset()
	s.clearTracks()

	s.browser, s.lister = src.Browser, nil
	if lister, ok := src.Browser.(sources.ArtistBrowser); ok {
		s.lister = lister
	}

	s.sourceKey, s.source, s.gen = src.Key, src.Name, gen
	s.artistList, s.albumList = paging.Position{Cursor: 0, Offset: 0}, paging.Position{Cursor: 0, Offset: 0}
	s.focus = PaneArtists
}

// unlisted reports whether the listed source cannot list its artists.
//
// Returns:
//   - bool: whether the view has opened on a source that is no [sources.ArtistBrowser].
func (s *State) unlisted() bool {
	return s.gen != 0 && s.lister == nil
}

// choose picks ref in place of the current pick, which it drops. A pick of a row derives its
// requests' context from parent.
//
// Parameters:
//   - parent: the context of the requests for the pick, such as the generation's.
//   - ref: the Ref of the picked row, or "" to pick nothing.
func (p *pick) choose(parent context.Context, ref string) {
	p.drop()

	if ref == "" {
		return
	}

	p.ref = ref
	//nolint:fatcontext // Each pick derives from the parent it is given, never from the pick before it.
	p.ctx, p.cancel = context.WithCancel(parent)
}

// drop picks nothing, cancels the requests of the current pick and counts a new pick, so its
// answers are dropped when they land. The context stays, ended, until the next pick.
func (p *pick) drop() {
	if p.cancel != nil {
		p.cancel()
	}

	p.cancel, p.ref = nil, ""
	p.seq++
}

// clamped keeps a column's cursor within its rows and scrolls the column to show it.
//
// Parameters:
//   - pos: the cursor and scroll position.
//   - length: how many rows the column holds.
//   - rows: how many rows it shows.
//
// Returns:
//   - paging.Position: the cursor and scroll position.
func clamped(pos paging.Position, length, rows int) paging.Position {
	pos.Cursor = max(min(pos.Cursor, length-1), 0)
	pos.Offset = paging.Scrolled(pos.Offset, pos.Cursor, rows, length)

	return pos
}

// Rows returns how many list rows each column of the Artists view shows in a main panel. The
// columns leave the panel's last inside row free, as the board does.
//
// Parameters:
//   - listRows: how many list rows the main panel shows, below a table's header.
//
// Returns:
//   - int: the number of rows.
func Rows(listRows int) int {
	return listRows - 1
}
