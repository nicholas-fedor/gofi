// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/artists/adding"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// pageMsg delivers one page of a source's artists, or why it could not be loaded.
type pageMsg struct {
	list.PageMsg[catalog.Artist]
}

// albumsMsg delivers one page of the picked artist's albums, or why it could not be loaded. Its key
// includes the artist pick the page was requested for.
type albumsMsg struct {
	list.PageMsg[catalog.Album]
}

// tracksMsg delivers the picked album's tracks, or why they could not be loaded.
type tracksMsg struct {
	// err is why the tracks could not be loaded, or nil.
	err error
	// key is the key of the source the tracks were asked of.
	key string
	// tracks are the album's tracks.
	tracks []catalog.Track
	// gen is the generation of the lineup the tracks were asked for in.
	gen uint64
	// seq is the album pick the tracks were asked for.
	seq uint64
}

// Update handles the messages of the Artists view, which are the pages of artists and albums, the
// tracks, and the steps of an artist's add.
//
// These arrive whether the view shows or not. It also handles Play next, which has the album or the
// track under the cursor play right after what plays.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was the Artists view's to handle.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case pageMsg:
		return s.landArtists(&msg), true
	case albumsMsg:
		return s.landAlbums(&msg), true
	case tracksMsg:
		s.landTracks(&msg)

		return nil, true
	case adding.AddListedMsg:
		return s.add.LandListed(&msg), true
	case adding.AddedMsg:
		return s.add.LandAdded(&msg), true
	case view.PlayNextMsg:
		return s.playNext(), true
	case view.ListingMsg:
		if msg.Why == view.Rescanned {
			return s.renew(), true
		}

		return nil, true
	default:
		return nil, false
	}
}

// askTracks returns the command that requests the picked album's tracks from the listed source,
// under the pick's context.
//
// Returns:
//   - tea.Cmd: the command, which delivers a TracksMsg.
func (s *State) askTracks() tea.Cmd {
	browser, ctx, ref, key, gen, seq := s.browser, s.album.ctx, s.album.ref, s.artists.Key(), s.artists.Gen(),
		s.album.seq

	return func() tea.Msg {
		tracks, err := browser.AlbumTracks(ctx, ref)
		if err != nil {
			err = fmt.Errorf("load tracks: %w", err)
		}

		return tracksMsg{err: err, key: key, tracks: tracks, gen: gen, seq: seq}
	}
}

// landAlbums takes in a page of the picked artist's albums and then asks for the pages still
// missing and picks the album under the cursor.
//
// A page for an older pick, generation, or source is dropped. A failure stops the column asking for
// more until the next pick.
//
// Parameters:
//   - msg: the page, or why it could not be loaded.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages and the picked album's tracks, or nil.
func (s *State) landAlbums(msg *albumsMsg) tea.Cmd {
	if _, gen := s.rt.Lineup.Generation(); !s.albums.Land(&msg.PageMsg, gen) {
		return nil
	}

	key := s.artists.Key()

	s.rt.Lineup.Report(msg.Gen, key, msg.Err)

	if msg.Err != nil {
		return nil
	}

	return tea.Batch(s.loadAlbums(), s.pickAlbum())
}

// landArtists takes in a page of artists and then asks for the pages still missing and picks the
// artist under the cursor.
//
// A page for an older generation or another source is dropped. The outcome sets the source's
// status, and a failure stops the column asking for more until the listing is dropped. Once the
// listing's total is known, it is the source's artist count.
//
// Parameters:
//   - msg: the page, or why it could not be loaded.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages and the picked artist's albums, or nil.
func (s *State) landArtists(msg *pageMsg) tea.Cmd {
	if _, gen := s.rt.Lineup.Generation(); !s.artists.Land(&msg.PageMsg, gen) {
		return nil
	}

	s.rt.Lineup.Report(msg.Gen, msg.Key, msg.Err)

	if msg.Err != nil {
		return nil
	}

	if length, more := s.artists.Length(); !more {
		s.rt.Lineup.Tallied(msg.Key, length)
	}

	return tea.Batch(s.loadArtists(), s.pickArtist())
}

// landTracks takes in the picked album's tracks. Tracks for an older pick, generation, or source
// are dropped.
//
// Parameters:
//   - msg: the tracks, or why they could not be loaded.
func (s *State) landTracks(msg *tracksMsg) {
	if !s.live(msg.gen, msg.key) || msg.seq != s.album.seq {
		return
	}

	s.rt.Lineup.Report(msg.gen, msg.key, msg.err)

	s.tracksDone = true

	if msg.err != nil {
		s.tracksErr = msg.err

		return
	}

	s.tracks = slices.Clone(msg.tracks)

	// The track cursor stays within the tracks, and the column scrolls to show it.
	s.trackList.Cursor = max(min(s.trackList.Cursor, len(s.tracks)-1), 0)
	s.trackList.Show(s.rows, len(s.tracks))
}

// listAlbums lists the picked artist's albums from the top, in the order the Albums tab keeps for
// one artist's albums, picking no album and emptying the Tracks column.
//
// Returns:
//   - tea.Cmd: the commands for the first pages of albums, or nil when no artist is picked.
func (s *State) listAlbums() tea.Cmd {
	_, gen := s.rt.Lineup.Generation()

	s.album.drop()
	s.clearTracks()

	var pager list.Pager[catalog.Album]

	s.ordered = s.albumOrder()

	if s.artist.ref != "" {
		pager = view.AlbumPager(s.browser, catalog.AlbumQuery{
			Artist: s.artist.ref, Genre: "", Decade: 0, Offset: 0, Limit: 0, Sort: s.ordered, Reversed: false,
		})
	}

	s.albums.Reset(pickKey(s.artists.Key(), s.artist.seq), gen, pager, s.paging)

	return s.loadAlbums()
}

// loadAlbums asks for the pages of the picked artist's albums missing around the album cursor,
// under the artist pick's context.
//
// Returns:
//   - tea.Cmd: one command per missing page. It is nil when nothing is picked or none is
//     missing, and when the listing is from an older generation.
func (s *State) loadAlbums() tea.Cmd {
	if s.artist.ref == "" {
		return nil
	}

	_, gen := s.rt.Lineup.Generation()

	return s.albums.Load(s.artist.ctx, gen)
}

// loadArtists asks for the pages of artists missing around the artist cursor, under the generation
// the listing belongs to.
//
// Returns:
//   - tea.Cmd: one command per missing page. It is nil when the source cannot list its artists
//     or none is missing, and when the listing is from an older generation.
func (s *State) loadArtists() tea.Cmd {
	ctx, gen := s.rt.Lineup.Generation()

	return s.artists.Load(ctx, gen)
}

// pickAlbum picks the album under the album cursor once it has loaded, and asks for its tracks.
//
// A new pick empties the Tracks column and cancels the requests of the one before it. A new artist
// cancels them too, since the pick's context derives from the artist pick's.
//
// Returns:
//   - tea.Cmd: the command for the tracks, or nil when the pick stays or nothing is picked.
func (s *State) pickAlbum() tea.Cmd {
	// While the cursor waits for its album to load again, the row under it is not its pick.
	if s.albums.Holding() {
		return nil
	}

	ref := ""
	if album, ok := s.albums.Focused(); ok {
		ref = album.Ref
	}

	if ref == s.album.ref {
		return nil
	}

	s.album.choose(s.artist.ctx, ref)
	s.clearTracks()

	if s.album.ref == "" {
		return nil
	}

	return s.askTracks()
}

// pickArtist picks the artist under the artist cursor once it has loaded, and asks for the first
// pages of its albums. A new pick empties the Albums and Tracks columns and cancels the requests of
// the one before it.
//
// Returns:
//   - tea.Cmd: the commands for the albums, or nil when the pick stays or nothing is picked.
func (s *State) pickArtist() tea.Cmd {
	// While the cursor waits for its artist to load again, the row under it is not its pick.
	if s.artists.Holding() {
		return nil
	}

	ref := ""
	if artist, ok := s.artists.Focused(); ok {
		ref = artist.Ref
	}

	if ref == s.artist.ref {
		return nil
	}

	ctx, _ := s.rt.Lineup.Generation()

	s.artist.choose(ctx, ref)

	return s.listAlbums()
}

// renew lists the source again in place under the current generation, after its listing changed
// behind the view, such as after a scan of the local files or a new copy of a server's listings.
//
// Each column keeps its cursor and its scroll position. The artist cursor goes back to its artist
// and the album cursor to its album once their rows load, and the picked album's tracks are asked
// for again.
//
// The artists load as the view opens. A view that lists another source starts over as it opens
// instead.
//
// Returns:
//   - tea.Cmd: the commands for the picked artist's albums and the picked album's tracks, or nil.
func (s *State) renew() tea.Cmd {
	ctx, gen := s.rt.Lineup.Generation()

	src, ok := s.rt.Lineup.Active()
	if !ok || src.Key != s.artists.Key() || !s.artists.Lists() {
		return nil
	}

	// A server offers more orders once gofi holds a copy of its listings. When that changes the
	// order in use, the listing starts from the top, such as after a choice in the sort menu.
	if s.order.Reoffer(src.ArtistSorts, src.ArtistSorts) {
		s.reset(&src, gen)

		return s.loadArtists()
	}

	s.artists.Refresh(gen, func(held, artist *catalog.Artist) bool { return held.Ref == artist.Ref })

	if s.artist.ref == "" {
		return nil
	}

	// The picks' requests ended with the generation before, and each pick makes its requests under
	// this one.
	s.artist.renew(ctx)
	s.albums.Refresh(gen, func(held, album *catalog.Album) bool { return held.Ref == album.Ref })

	if s.album.ref == "" {
		return s.loadAlbums()
	}

	s.album.renew(s.artist.ctx)

	return tea.Batch(s.loadAlbums(), s.askTracks())
}

// artistPager returns what asks a source for a page of its artists in an order.
//
// Parameters:
//   - lister: lists the source's artists, or nil for a source that cannot.
//   - sort: the order.
//   - reversed: whether the order runs the other way.
//
// Returns:
//   - list.Pager[catalog.Artist]: the pager, or nil for a source that cannot list its artists.
func artistPager(lister source.ArtistBrowser, sort catalog.ArtistSort, reversed bool) list.Pager[catalog.Artist] {
	if lister == nil {
		return nil
	}

	return func(ctx context.Context, offset, limit int) (catalog.Page[catalog.Artist], error) {
		page, err := lister.Artists(ctx, catalog.ArtistQuery{
			Offset: offset, Limit: limit, Sort: sort, Reversed: reversed,
		})
		if err != nil {
			return catalog.Page[catalog.Artist]{}, fmt.Errorf("load artists: %w", err)
		}

		return page, nil
	}
}

// pickKey returns the key of the Albums column's listing, which is made of the source's key and the
// artist pick. A page requested for an earlier pick is dropped, even one of the same artist.
//
// Parameters:
//   - key: the key of the listed source.
//   - seq: the artist pick.
//
// Returns:
//   - string: the key.
func pickKey(key string, seq uint64) string {
	return key + "#" + strconv.FormatUint(seq, 10)
}
