// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// artistsPageMsg delivers one page of a source's artists, or why it could not be loaded.
type artistsPageMsg struct {
	// err is why the page could not be loaded, or nil.
	err error
	// key is the key of the source the page was asked of.
	key string
	// page is the page the source returned.
	page sources.Page[sources.Artist]
	// index is the index of the page in the listing.
	index int
	// gen is the generation of the source set the page was asked for in.
	gen uint64
}

// artistsAlbumsMsg delivers one page of the picked artist's albums, or why it could not be
// loaded.
type artistsAlbumsMsg struct {
	// err is why the page could not be loaded, or nil.
	err error
	// key is the key of the source the page was asked of.
	key string
	// page is the page the source returned.
	page sources.Page[sources.Album]
	// index is the index of the page in the listing.
	index int
	// gen is the generation of the source set the page was asked for in.
	gen uint64
	// seq is the artist pick the page was asked for.
	seq uint64
}

// artistsTracksMsg delivers the picked album's tracks, or why they could not be loaded.
type artistsTracksMsg struct {
	// err is why the tracks could not be loaded, or nil.
	err error
	// key is the key of the source the tracks were asked of.
	key string
	// tracks are the album's tracks.
	tracks []sources.Track
	// gen is the generation of the source set the tracks were asked for in.
	gen uint64
	// seq is the album pick the tracks were asked for.
	seq uint64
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
func (s *artistsState) landAlbums(msg *artistsAlbumsMsg) tea.Cmd {
	if !s.live(msg.gen, msg.key) || msg.seq != s.artist.seq {
		return nil
	}

	s.lineup.report(msg.gen, msg.key, msg.err)

	if msg.err != nil {
		s.log.Warn().Err(msg.err).Str("source", msg.key).Msg("could not load albums")
		s.albums.fail(msg.index, msg.err)

		return nil
	}

	s.albums.store(msg.index, msg.page)

	length, _ := s.albums.length()

	s.albumList = artistsClamped(s.albumList, length, s.rows)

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
func (s *artistsState) landArtists(msg *artistsPageMsg) tea.Cmd {
	if !s.live(msg.gen, msg.key) {
		return nil
	}

	s.lineup.report(msg.gen, msg.key, msg.err)

	if msg.err != nil {
		s.log.Warn().Err(msg.err).Str("source", msg.key).Msg("could not load artists")
		s.artists.fail(msg.index, msg.err)

		return nil
	}

	s.artists.store(msg.index, msg.page)

	length, more := s.artists.length()
	if !more {
		s.lineup.tallied(msg.key, kindArtists, length)
	}

	s.artistList = artistsClamped(s.artistList, length, s.rows)

	return tea.Batch(s.loadArtists(), s.pickArtist())
}

// landTracks takes in the picked album's tracks. Tracks for an older pick, generation or
// source are dropped.
//
// Parameters:
//   - msg: the tracks, or why they could not be loaded.
func (s *artistsState) landTracks(msg *artistsTracksMsg) {
	if !s.live(msg.gen, msg.key) || msg.seq != s.album.seq {
		return
	}

	s.lineup.report(msg.gen, msg.key, msg.err)

	s.tracksDone = true

	if msg.err != nil {
		s.log.Warn().Err(msg.err).Str("source", msg.key).Msg("could not load tracks")

		s.tracksErr = msg.err

		return
	}

	s.tracks = slices.Clone(msg.tracks)
	s.trackList = artistsClamped(s.trackList, len(s.tracks), s.rows)
}

// update handles the messages of the Artists view: the pages of artists and albums and the
// tracks, which arrive whether the view shows or not.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was the Artists view's to handle.
func (s *artistsState) update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case artistsPageMsg:
		return s.landArtists(&msg), true
	case artistsAlbumsMsg:
		return s.landAlbums(&msg), true
	case artistsTracksMsg:
		s.landTracks(&msg)

		return nil, true
	default:
		return nil, false
	}
}
