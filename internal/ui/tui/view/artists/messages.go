// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/list"
)

// pageMsg delivers one page of a source's artists, or why it could not be loaded.
type pageMsg struct {
	list.PageMsg[media.Artist]
}

// albumsMsg delivers one page of the picked artist's albums, or why it could not be loaded. Its
// key carries the artist pick it was asked for.
type albumsMsg struct {
	list.PageMsg[media.Album]
}

// tracksMsg delivers the picked album's tracks, or why they could not be loaded.
type tracksMsg struct {
	// err is why the tracks could not be loaded, or nil.
	err error
	// key is the key of the source the tracks were asked of.
	key string
	// tracks are the album's tracks.
	tracks []media.Track
	// gen is the generation of the lineup the tracks were asked for in.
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
func (s *State) landAlbums(msg *albumsMsg) tea.Cmd {
	if _, gen := s.deps.Lineup.Generation(); !s.albums.Land(&msg.PageMsg, gen) {
		return nil
	}

	key := s.artists.Key()

	s.deps.Lineup.Report(msg.Gen, key, msg.Err)

	if msg.Err != nil {
		s.deps.Log.Warn().Err(msg.Err).Str("source", key).Msg("could not load albums")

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
	if _, gen := s.deps.Lineup.Generation(); !s.artists.Land(&msg.PageMsg, gen) {
		return nil
	}

	s.deps.Lineup.Report(msg.Gen, msg.Key, msg.Err)

	if msg.Err != nil {
		s.deps.Log.Warn().Err(msg.Err).Str("source", msg.Key).Msg("could not load artists")

		return nil
	}

	if length, more := s.artists.Length(); !more {
		s.deps.Lineup.Tallied(msg.Key, length)
	}

	return tea.Batch(s.loadArtists(), s.pickArtist())
}

// landTracks takes in the picked album's tracks. Tracks for an older pick, generation or
// source are dropped.
//
// Parameters:
//   - msg: the tracks, or why they could not be loaded.
func (s *State) landTracks(msg *tracksMsg) {
	if !s.live(msg.gen, msg.key) || msg.seq != s.album.seq {
		return
	}

	s.deps.Lineup.Report(msg.gen, msg.key, msg.err)

	s.tracksDone = true

	if msg.err != nil {
		s.deps.Log.Warn().Err(msg.err).Str("source", msg.key).Msg("could not load tracks")

		s.tracksErr = msg.err

		return
	}

	s.tracks = slices.Clone(msg.tracks)
	s.trackList = clamped(s.trackList, len(s.tracks), s.rows)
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
	case tracksMsg:
		s.landTracks(&msg)

		return nil, true
	case addListedMsg:
		return s.landListed(&msg), true
	case addedMsg:
		return s.landAdded(&msg), true
	default:
		return nil, false
	}
}
