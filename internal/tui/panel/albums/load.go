// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// pageMsg delivers one page of a source's albums, or why it could not be loaded.
type pageMsg struct {
	list.PageMsg[catalog.Album]
}

// playMsg asks the Albums view to play the album under the cursor from its first track, in place of
// the queue, as the album's context menu does. The view loads the album's tracks outside the update
// loop and plays them as the album detail's Play and Shuffle buttons do.
type playMsg struct {
	// shuffle reports whether shuffle turns on before the album plays.
	shuffle bool
}

// Update handles the messages of the Albums view: the pages of albums and the album detail's
// tracks, which arrive whether the view shows or not. It also takes what the TUI hands the views: a
// new listing of the active source, a tab's key, and an artist or an album to open. Play next has
// the album detail's track under the cursor play right after what plays.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the commands for the pages still missing, or nil.
//   - bool: whether the message was the Albums view's to handle.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case pageMsg:
		return s.land(&msg), true
	case playMsg:
		return s.withFocused(detail.Start(detail.PlayZone{Shuffle: msg.shuffle}, s.rt.Player)), true
	case view.PlayNextMsg:
		return s.detail.EnqueueTrack(view.PlayNext), true
	default:
		if s.detail.Update(msg) {
			return nil, true
		}

		return s.follow(msg)
	}
}

// load asks the active source for the pages of albums missing around the cursor. It asks under
// the current generation, so a source switch cancels them. While the artist filter is set, the
// pages hold only that artist's albums. While the grid shows, the pages cover its cards rather
// than the list's rows. The pages come in the order the sort menu puts in use. An open album
// detail asks for its tracks again in a new generation, such as after a refresh.
//
// Returns:
//   - tea.Cmd: one command per missing page and the album detail's tracks, or nil when there is
//     no source or nothing is missing.
func (s *State) load() tea.Cmd {
	src, ok := s.rt.Lineup.Active()
	if !ok {
		return nil
	}

	ctx, gen := s.rt.Lineup.Generation()

	s.albums.Follow(src.Key, gen, s.pager(&src), s.paging(&src))

	if s.grid.On() {
		return tea.Batch(s.albums.LoadAround(ctx, gen, s.grid.Visible()), s.detail.Load())
	}

	return tea.Batch(s.albums.Load(ctx, gen), s.detail.Load())
}

// follow takes what the TUI hands the views, which the Albums view follows whether it shows or not:
//   - a new listing of the active source: another source drops the artist filter and the album
//     detail, a refresh lists from the top, a scan keeps the cursor on its album, and a dropped
//     filter lists every album again.
//   - a tab's key, which closes the album detail.
//   - an artist to open, once its source is the active one: the view lists the artist's albums.
//   - an album to open, once its source is the active one: the view lists every album of the
//     source with the album's detail open over them.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the commands for the first pages and the detail's tracks, or nil.
//   - bool: whether the message was one the view follows.
func (s *State) follow(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case view.ListingMsg:
		s.startOver(msg.Why)

		return s.load(), true
	case shelvesMsg:
		s.landShelves(&msg)

		return nil, true
	case view.TabKeyMsg:
		s.detail.Close()

		return nil, true
	case view.OpenArtistMsg:
		s.detail.Close()
		s.filter(listedArtist{Ref: msg.Artist.Ref, Name: msg.Artist.Name})
		s.Show()

		return s.load(), true
	case view.OpenAlbumMsg:
		s.filter(listedArtist{Ref: "", Name: ""})
		s.Show()

		return tea.Batch(s.detail.Open(&msg.Album, msg.Track), s.load()), true
	default:
		return nil, false
	}
}

// land takes in a page of albums and asks for the pages still missing. A page asked for in an
// older generation or of another source is stale and dropped. The outcome of a page that counts
// sets the source's status. Once the total of the full listing is known, it sets the source's
// count too. After a scan listed the local files again, the cursor goes back to its album once
// the album's row lands. The total of one artist's albums does not count the source. Nor does
// the total of a random listing, which counts one sample, or the total of the favorites alone.
//
// Parameters:
//   - msg: the page, or why it could not be loaded.
//
// Returns:
//   - tea.Cmd: the commands for the pages still missing, or nil.
func (s *State) land(msg *pageMsg) tea.Cmd {
	src, ok := s.rt.Lineup.Active()
	if _, gen := s.rt.Lineup.Generation(); !ok || msg.Key != src.Key || !s.albums.Land(&msg.PageMsg, gen) {
		return nil
	}

	s.rt.Lineup.Report(msg.Gen, msg.Key, msg.Err)

	if msg.Err != nil {
		s.held = ""

		return nil
	}

	total, more := s.albums.Length()
	if !more && s.listsEvery() {
		s.rt.Lineup.Tallied(msg.Key, total)
	}

	s.keep()

	cmd := s.load()

	// Once every page around the cursor has landed without the album, it is not near enough to
	// find. The cursor stays where it is.
	if s.albums.Idle() {
		s.held = ""
	}

	return cmd
}

// pager returns what asks a source for a page of albums, in the order in use for the listing.
// While the artist filter is set, the pages are filtered to the artist, and while a genre or a
// decade is, to the genre's or the decade's albums. While Favorites only
// lists them, the pages hold the source's favorite albums alone.
//
// Parameters:
//   - src: the active source.
//
// Returns:
//   - list.Pager[catalog.Album]: the pager, which reads nothing of the state when it asks.
func (s *State) pager(src *source.Connection) list.Pager[catalog.Album] {
	browser := src.Browser
	query := catalog.AlbumQuery{
		Artist: s.artist.Ref, Genre: s.shelf.genre, Decade: s.shelf.decade, Offset: 0, Limit: 0,
		Sort: s.order.inUse(s.artist), Reversed: s.order.reversed(s.artist),
	}

	if s.listsFavorites() {
		browser = library.FavoriteAlbums{Lister: s.rt.Favorites, Browser: browser, Key: src.Key}
	}

	return view.AlbumPager(browser, query)
}

// paging returns how the listing loads: as the source's listings do, but on demand while
// Favorites only lists, since each favorite album asks the source for its tracks.
//
// Parameters:
//   - src: the source listed.
//
// Returns:
//   - catalog.Paging: the paging.
func (s *State) paging(src *source.Connection) catalog.Paging {
	if s.listsFavorites() {
		return catalog.Paging{Rows: 0, Fill: false, Local: src.Paging.Local}
	}

	return src.Paging
}

// startOver readies the listing to start over, as the reason it does asks.
//
// Parameters:
//   - why: why the listing starts over.
func (s *State) startOver(why view.Relist) {
	switch why {
	case view.Switched:
		s.filter(listedArtist{Ref: "", Name: ""})

		s.shelf.genres, s.shelf.decades, s.shelf.menu = nil, nil, menuOrders
		s.detail.Close()
		s.Show()
	case view.Rescanned:
		s.rescan()
	case view.Unfiltered:
		s.filter(listedArtist{Ref: "", Name: ""})
		s.Show()
	default:
		// A refresh lists the source from the top.
		s.Show()
	}
}
