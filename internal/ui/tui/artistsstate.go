// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// artistsPane is one column of the Artists view.
type artistsPane int

// artistsPick is the row of a column whose listing the next column shows, such as the artist
// whose albums the Albums column lists, with the requests made for it. Each pick counts as a
// new one, so the answers to the requests of an earlier pick can be dropped, even when it picked
// the same row.
type artistsPick struct {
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

// artistsState is the state of the Artists view: the artists of the active source, the albums
// of the artist under the artist cursor, and the tracks of the album under the album cursor.
// The artists load page by page under the source set's generation. The albums and the tracks
// follow the cursors, each under a pick of its own, so moving a cursor cancels what the move
// leaves behind without touching the generation.
//
// It holds no lock, so only the update loop may use it.
type artistsState struct {
	// lineup holds the sources, which one is active, and the generation of its requests.
	lineup *sourceSet
	// sort holds the order of one artist's albums, which the Albums column lists in, shared with
	// the Albums tab.
	sort *sortMenu
	// ctrl receives the playback commands.
	ctrl Controls
	// run turns work into a command that runs outside the update loop, under the root context.
	run runFunc
	// call turns a controller call into a command that reports its failure as an errMsg.
	call callFunc
	// browser is the browser of the listed source, or nil before the view first opens.
	browser sources.Browser
	// lister lists the artists of the listed source, or is nil when the source cannot.
	lister sources.ArtistBrowser
	// tracksErr is why the picked album's tracks could not be loaded, or nil.
	tracksErr error
	// artists holds the artists of the listed source that have loaded, sorted by name.
	artists *paging.Window[sources.Artist]
	// albums holds the albums of the picked artist that have loaded.
	albums *paging.Window[sources.Album]
	// log receives the failures to load.
	log *zerolog.Logger
	// artist is the artist whose albums the Albums column lists.
	artist artistsPick
	// album is the album whose tracks the Tracks column lists.
	album artistsPick
	// sourceKey is the key of the listed source, or "" before the view first opens.
	sourceKey string
	// source is the display name of the listed source, such as "Local".
	source string
	// tracks holds the tracks of the picked album, in disc and track order.
	tracks []sources.Track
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
	focus artistsPane
	// tracksDone reports whether the picked album's tracks have loaded or failed.
	tracksDone bool
}

// The columns of the Artists view, left to right.
const (
	// artistsPaneArtists lists the artists of the source.
	artistsPaneArtists artistsPane = iota + 1
	// artistsPaneAlbums lists the albums of the artist under the artist cursor.
	artistsPaneAlbums
	// artistsPaneTracks lists the tracks of the album under the album cursor.
	artistsPaneTracks
)

// newArtistsState returns the Artists view with nothing listed. The first open lists the
// active source.
//
// Parameters:
//   - lineup: the sources, which say which one is active and the generation of its requests.
//   - sort: the Albums tab's orders, whose order for one artist's albums the Albums column lists
//     in.
//   - ctrl: the controller the play and add keys drive.
//   - run: turns work into a command that runs outside the update loop, under the root context.
//   - call: turns a controller call into a command that reports its failure, such as
//     [Model.call].
//   - log: receives the failures to load.
//
// Returns:
//   - *artistsState: the view, with the Artists column in focus.
func newArtistsState(
	lineup *sourceSet, sort *sortMenu, ctrl Controls, run runFunc, call callFunc, log *zerolog.Logger,
) *artistsState {
	return &artistsState{
		lineup: lineup, sort: sort, ctrl: ctrl, run: run, call: call, browser: nil, lister: nil, tracksErr: nil,
		artists: paging.NewWindow[sources.Artist](paging.DefaultPageSize), log: log,
		albums: paging.NewWindow[sources.Album](paging.DefaultPageSize), sourceKey: "", source: "", tracks: nil,
		artist: artistsPick{ctx: nil, cancel: nil, ref: "", seq: 0}, artistList: paging.Position{Cursor: 0, Offset: 0},
		album: artistsPick{ctx: nil, cancel: nil, ref: "", seq: 0}, albumList: paging.Position{Cursor: 0, Offset: 0},
		trackList: paging.Position{Cursor: 0, Offset: 0}, gen: 0, rows: 0, focus: artistsPaneArtists, tracksDone: false,
	}
}

// clearTracks empties the Tracks column for a new album pick.
func (s *artistsState) clearTracks() {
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
func (s *artistsState) count(pane artistsPane) int {
	switch pane {
	case artistsPaneArtists:
		return s.artists.Bound()
	case artistsPaneAlbums:
		return s.albums.Bound()
	default:
		return len(s.tracks)
	}
}

// crumbs returns the breadcrumb after the app name: the view, then the artist under the
// artist cursor once it has loaded.
//
// Returns:
//   - []string: the parts of the breadcrumb, the last one being the current place.
func (s *artistsState) crumbs() []string {
	artist, ok := s.artists.Row(s.artistList.Cursor)
	if !ok || artist.Name == "" {
		return []string{tabArtists.title()}
	}

	return []string{tabArtists.title(), artist.Name}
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
func (s *artistsState) live(gen uint64, key string) bool {
	if _, current := s.lineup.generation(); s.gen != current {
		return false
	}

	return gen == s.gen && key == s.sourceKey
}

// open lists the active source. A listing from another source or an older generation, such as
// one from before a source switch or a refresh, is dropped first, with the cursors back at the
// top and the Artists column in focus. Otherwise the listing stays as it is.
//
// Returns:
//   - tea.Cmd: the commands for the pages of artists missing around the cursor, or nil.
func (s *artistsState) open() tea.Cmd {
	src, ok := s.lineup.active()
	if !ok {
		return nil
	}

	if _, gen := s.lineup.generation(); gen != s.gen || src.Key != s.sourceKey {
		s.reset(&src, gen)
	}

	return s.loadArtists()
}

// position returns the cursor and scroll position of a column.
//
// Parameters:
//   - pane: the column.
//
// Returns:
//   - paging.Position: the cursor and scroll position.
func (s *artistsState) position(pane artistsPane) paging.Position {
	switch pane {
	case artistsPaneArtists:
		return s.artistList
	case artistsPaneAlbums:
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
func (s *artistsState) positionOf(pane artistsPane) *paging.Position {
	switch pane {
	case artistsPaneArtists:
		return &s.artistList
	case artistsPaneAlbums:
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
func (s *artistsState) reset(src *Source, gen uint64) {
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
	s.focus = artistsPaneArtists
}

// resize takes how many list rows each column shows, keeps the cursors in view, and asks for
// the pages the taller columns may now show.
//
// Parameters:
//   - rows: the list rows of each column, as artistsRows gives them.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
func (s *artistsState) resize(rows int) tea.Cmd {
	s.rows = max(rows, 0)

	for _, pane := range []artistsPane{artistsPaneArtists, artistsPaneAlbums, artistsPaneTracks} {
		pos := s.positionOf(pane)

		pos.Offset = paging.Scrolled(pos.Offset, pos.Cursor, s.rows, s.count(pane))
	}

	return tea.Batch(s.loadArtists(), s.loadAlbums())
}

// unlisted reports whether the listed source cannot list its artists.
//
// Returns:
//   - bool: whether the view has opened on a source that is no [sources.ArtistBrowser].
func (s *artistsState) unlisted() bool {
	return s.gen != 0 && s.lister == nil
}

// choose picks ref in place of the current pick, which it drops. A pick of a row derives its
// requests' context from parent.
//
// Parameters:
//   - parent: the context of the requests for the pick, such as the generation's.
//   - ref: the Ref of the picked row, or "" to pick nothing.
func (p *artistsPick) choose(parent context.Context, ref string) {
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
func (p *artistsPick) drop() {
	if p.cancel != nil {
		p.cancel()
	}

	p.cancel, p.ref = nil, ""
	p.seq++
}

// artistsClamped keeps a column's cursor within its rows and scrolls the column to show it.
//
// Parameters:
//   - pos: the cursor and scroll position.
//   - length: how many rows the column holds.
//   - rows: how many rows it shows.
//
// Returns:
//   - paging.Position: the cursor and scroll position.
func artistsClamped(pos paging.Position, length, rows int) paging.Position {
	pos.Cursor = max(min(pos.Cursor, length-1), 0)
	pos.Offset = paging.Scrolled(pos.Offset, pos.Cursor, rows, length)

	return pos
}

// artistsRows returns how many list rows each column of the Artists view shows. The columns
// leave the panel's last inside row free, as the board does.
//
// Parameters:
//   - height: the window height.
//
// Returns:
//   - int: the number of rows.
func artistsRows(height int) int {
	return listRows(height) - 1
}
