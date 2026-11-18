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
)

// pageMsg delivers one page of a source's artists, or why it could not be loaded.
type pageMsg struct {
	list.PageMsg[catalog.Artist]
}

// albumsMsg delivers one page of the picked artist's albums, or why it could not be loaded. Its
// key carries the artist pick it was asked for.
type albumsMsg struct {
	list.PageMsg[catalog.Album]
}

// TracksMsg delivers the picked album's tracks, or why they could not be loaded.
type TracksMsg struct {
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

// Update handles the messages of the Artists view: the pages of artists and albums, the tracks,
// and the steps of an artist's add, which arrive whether the view shows or not.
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
	case TracksMsg:
		s.landTracks(&msg)

		return nil, true
	case adding.AddListedMsg:
		return s.add.LandListed(&msg), true
	case adding.AddedMsg:
		return s.add.LandAdded(&msg), true
	default:
		return nil, false
	}
}

// askTracks returns the command that asks the listed source for the picked album's tracks,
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

		return TracksMsg{err: err, key: key, tracks: tracks, gen: gen, seq: seq}
	}
}

// landAlbums takes in a page of the picked artist's albums, then asks for the pages still
// missing and picks the album under the cursor. A page for an older pick, generation or source
// is dropped. A failure stops the column asking for more until the next pick.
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

// landArtists takes in a page of artists, then asks for the pages still missing and picks the
// artist under the cursor. A page for an older generation or another source is dropped. The
// outcome sets the source's status, and a failure stops the column asking for more until the
// listing is dropped. Once the listing's total is known, it is the source's artist count.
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

// landTracks takes in the picked album's tracks. Tracks for an older pick, generation or
// source are dropped.
//
// Parameters:
//   - msg: the tracks, or why they could not be loaded.
func (s *State) landTracks(msg *TracksMsg) {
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
	s.trackList = clamped(s.trackList, len(s.tracks), s.rows)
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

// loadArtists asks for the pages of artists missing around the artist cursor, under the
// generation the listing belongs to.
//
// Returns:
//   - tea.Cmd: one command per missing page. It is nil when the source cannot list its artists
//     or none is missing, and when the listing is from an older generation.
func (s *State) loadArtists() tea.Cmd {
	ctx, gen := s.rt.Lineup.Generation()

	return s.artists.Load(ctx, gen)
}

// pickAlbum picks the album under the album cursor once it has loaded, and asks for its
// tracks. A new pick empties the Tracks column and cancels the requests of the one before it.
// The pick's requests derive from the artist pick's, so a new artist cancels them too.
//
// Returns:
//   - tea.Cmd: the command for the tracks, or nil when the pick stays or nothing is picked.
func (s *State) pickAlbum() tea.Cmd {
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

// pickArtist picks the artist under the artist cursor once it has loaded, and asks for the
// first pages of its albums. A new pick empties the Albums and Tracks columns and cancels the
// requests of the one before it.
//
// Returns:
//   - tea.Cmd: the commands for the albums, or nil when the pick stays or nothing is picked.
func (s *State) pickArtist() tea.Cmd {
	ref := ""
	if artist, ok := s.artists.Focused(); ok {
		ref = artist.Ref
	}

	if ref == s.artist.ref {
		return nil
	}

	ctx, gen := s.rt.Lineup.Generation()

	s.artist.choose(ctx, ref)
	s.album.drop()
	s.clearTracks()

	var pager list.Pager[catalog.Album]

	if ref != "" {
		pager = albumPager(s.browser, ref, s.order())
	}

	s.albums.Reset(pickKey(s.artists.Key(), s.artist.seq), gen, pager)

	return s.loadAlbums()
}

// albumPager returns what asks a source for a page of an artist's albums, in an order.
//
// Parameters:
//   - browser: the browser of the artist's source.
//   - artist: the Ref of the artist.
//   - order: the order of the albums, as the Albums tab lists one artist's albums when the
//     artist is picked.
//
// Returns:
//   - list.Pager[catalog.Album]: the pager.
func albumPager(browser source.Browser, artist string, order catalog.AlbumSort) list.Pager[catalog.Album] {
	return func(ctx context.Context, offset, limit int) (catalog.Page[catalog.Album], error) {
		page, err := browser.Albums(ctx, catalog.AlbumQuery{Artist: artist, Offset: offset, Limit: limit, Sort: order})
		if err != nil {
			return catalog.Page[catalog.Album]{}, fmt.Errorf("load albums: %w", err)
		}

		return page, nil
	}
}

// artistPager returns what asks a source for a page of its artists.
//
// Parameters:
//   - lister: lists the source's artists, or nil for a source that cannot.
//
// Returns:
//   - list.Pager[catalog.Artist]: the pager, or nil for a source that cannot list its artists.
func artistPager(lister source.ArtistBrowser) list.Pager[catalog.Artist] {
	if lister == nil {
		return nil
	}

	return func(ctx context.Context, offset, limit int) (catalog.Page[catalog.Artist], error) {
		page, err := lister.Artists(ctx, catalog.ListQuery{Offset: offset, Limit: limit})
		if err != nil {
			return catalog.Page[catalog.Artist]{}, fmt.Errorf("load artists: %w", err)
		}

		return page, nil
	}
}

// pickKey returns the key the Albums column's listing carries: the source's key and the artist
// pick. A page asked for an earlier pick is dropped, even one of the same artist.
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
