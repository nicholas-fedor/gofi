// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// The sample data of the Navidrome Playlists board and the two-disc album board.
const (
	// boardServerPlaylists is how many playlists the boards' Navidrome server lists.
	boardServerPlaylists = 11
	// boardTripHopRef is the Ref of Trip Hop Essentials, the Navidrome playlist the board plays
	// from.
	boardTripHopRef = "pl-trip-hop"
	// boardDiscsRef is the Ref of OK Computer OKNOTOK 1997 2017, the two-disc album board's album.
	boardDiscsRef = "al-oknotok"
)

// playlistsBoard sets up the TUI state of the Navidrome Playlists board, which lists the server's
// 11 playlists with Navidrome marked in the sidebar. The two-disc album board shows OK Computer
// OKNOTOK's detail over the Albums board.
//
// Parameters:
//   - t: the test.
//   - vw: the state to set up.
//   - board: the board's name.
//
// Returns:
//   - bool: whether board is one of these boards.
func playlistsBoard(t *testing.T, vw *view, board string) bool {
	t.Helper()

	switch board {
	case "playlists-120x36-navidrome":
		vw.lists.key, vw.lists.shelf.source, vw.active = designtest.ServerKey, boardServerName, 2
		// The board highlights Sunday Morning, the third playlist.
		vw.lists.shelf.albumList.Cursor = 2

		deliver(vw.lists.shelf.albums, 0, serverPlaylistPage())
	case "album-detail-120x36-discs":
		deliver(vw.shelf.albums, 0, listingPage(designAlbums(), 0, designAlbumCount))
		vw.shelf.detail = discsDetail(t)

		return true
	default:
		return false
	}

	vw.lineup = playlistsLineup()
	vw.tab = tabPlaylists

	return true
}

// serverPlaylistPage returns the page of the 11 playlists the Navidrome board lists, in the
// server's order, nick's and sarah's.
func serverPlaylistPage() sources.Page[sources.Album] {
	// playlists lists the board's rows with their track counts and lengths.
	playlists := []struct {
		title, owner string
		length       time.Duration
		tracks       int
	}{
		{"Trip Hop Essentials", "nick", hms(3, 18, 27), 42},
		{"Late Night", "nick", hms(1, 52, 40), 27},
		{"Sunday Morning", "sarah", hms(2, 21, 9), 35},
		{"Focus", "nick", hms(4, 47, 13), 64},
		{"Road Trip 2026", "sarah", hms(5, 56, 2), 88},
		{"Bristol Sound", "nick", hms(2, 24, 55), 31},
		{"Kitchen Disco", "sarah", hms(3, 12, 44), 50},
		{"Warp Classics", "nick", hms(3, 41, 30), 46},
		{"Rainy Day", "nick", hms(1, 38, 16), 23},
		{"Running", "sarah", hms(2, 31, 58), 40},
		{"Starred Jazz", "nick", hms(2, 9, 47), 19},
	}

	rows := make([]sources.Album, 0, len(playlists))

	for i, each := range playlists {
		ref := fmt.Sprintf("pl-%02d", i)
		if i == 0 {
			ref = boardTripHopRef
		}

		rows = append(rows, playlistAlbum(&sources.Playlist{
			Source: designtest.ServerKey, Ref: ref, Title: each.title, Owner: each.owner, Count: each.tracks,
			Duration: each.length,
		}))
	}

	return sources.Page[sources.Album]{Items: rows, Total: len(rows)}
}

// serverPlaylistPlayback returns the history state played from Trip Hop Essentials on
// Navidrome: every entry comes from the server and names the playlist as where it was queued
// from, as playlistQueue queues it.
func serverPlaylistPlayback() playback.State {
	st := designtest.ServerState()

	for i := range st.Queue {
		st.Queue[i].Item.From = playback.Origin{Source: designtest.ServerKey, Ref: boardTripHopRef}
	}

	return st
}

// discsDetail returns the detail of OK Computer OKNOTOK 1997 2017 as the two-disc album board
// shows it: the twelve tracks of its first disc and the eleven of its second loaded, in FLAC at 16
// bits and 44.1 kHz, with the cursor on the first.
func discsDetail(t *testing.T) *albumDetailState {
	t.Helper()

	// discs lists the album's tracks by disc, with their lengths.
	discs := [][]struct {
		title  string
		length time.Duration
	}{
		{
			{"Airbag", designtest.MinSec(4, 44)},
			{"Paranoid Android", designtest.MinSec(6, 23)},
			{"Subterranean Homesick Alien", designtest.MinSec(4, 27)},
			{"Exit Music (For a Film)", designtest.MinSec(4, 24)},
			{"Let Down", designtest.MinSec(4, 59)},
			{"Karma Police", designtest.MinSec(4, 21)},
			{"Fitter Happier", designtest.MinSec(1, 57)},
			{"Electioneering", designtest.MinSec(3, 50)},
			{"Climbing Up the Walls", designtest.MinSec(4, 45)},
			{"No Surprises", designtest.MinSec(3, 48)},
			{"Lucky", designtest.MinSec(4, 19)},
			{"The Tourist", designtest.MinSec(5, 24)},
		},
		{
			{"I Promise", designtest.MinSec(3, 59)},
			{"Man of War", designtest.MinSec(4, 29)},
			{"Lift", designtest.MinSec(4, 6)},
			{"Lull", designtest.MinSec(2, 15)},
			{"Meeting in the Aisle", designtest.MinSec(3, 7)},
			{"Melatonin", designtest.MinSec(2, 8)},
			{"A Reminder", designtest.MinSec(3, 52)},
			{"Polyethylene (Parts 1 & 2)", designtest.MinSec(4, 23)},
			{"Pearly*", designtest.MinSec(3, 34)},
			{"Palo Alto", designtest.MinSec(3, 44)},
			{"How I Made My Millions", designtest.MinSec(3, 27)},
		},
	}

	encoding := playback.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100, Bitrate: 0}

	var (
		tracks []sources.Track
		length time.Duration
	)

	for disc, songs := range discs {
		for i, song := range songs {
			tracks = append(tracks, sources.Track{
				Source: sources.LocalKey, Ref: fmt.Sprintf("/music/oknotok/%d-%02d.flac", disc+1, i+1), Title: song.title,
				Artist: "Radiohead", Album: "OK Computer OKNOTOK 1997 2017", AlbumRef: boardDiscsRef, Format: encoding,
				Year: 2017, Disc: disc + 1, Number: i + 1, Duration: song.length,
			})
			length += song.length
		}
	}

	album := sources.Album{
		Source: sources.LocalKey, Ref: boardDiscsRef, Title: "OK Computer OKNOTOK 1997 2017", Artist: "Radiohead",
		Genre: "Art rock", Year: 2017, Tracks: len(tracks), Duration: length,
	}

	detail := newAlbumDetail(&album, mocks.NewMockControls(t), nil)
	detail.resize(panelHeight(36))

	detail.land(&albumTracksMsg{key: sources.LocalKey, ref: boardDiscsRef, tracks: tracks})
	require.True(t, detail.loaded)

	return detail
}
