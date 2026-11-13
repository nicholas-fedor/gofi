// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	albumsview "github.com/nicholas-fedor/gofi/internal/tui/panel/albums"
	playlistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/playlists"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// The sample data of the Navidrome Playlists board and the two-disc album board.
const (
	// boardServerPlaylists is how many playlists the boards' Navidrome server lists.
	boardServerPlaylists = playlists.ServerPlaylists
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
		width, height := boardSize(board)
		server := playlistsview.Source{
			Lists: &playlists.PlaylistLister{Listing: playlists.ServerPlaylistRows()}, Key: designtest.ServerKey,
			Name: boardServerName,
		}

		// The board highlights Sunday Morning, the third playlist.
		vw.lists = boardPlaylistsView(t, width, height, server, nil, 2)
		vw.active = 2
	case "album-detail-120x36-discs":
		vw.albums = localBoardAlbums(t, layout.FullMinWidth, 36)
		vw.albums = discsDetail(t)
		vw.register(panelview.TabAlbums, vw.albums)

		return true
	default:
		return false
	}

	vw.lineup = playlistsLineup()
	vw.tab = panelview.TabPlaylists

	return true
}

// discsDetail returns the detail of OK Computer OKNOTOK 1997 2017 as the two-disc album board shows
// it. The twelve tracks of its first disc and the eleven of its second are loaded, in FLAC at
// 16 bits and 44.1 kHz. The cursor is on the first.
func discsDetail(t *testing.T) *albumsview.State {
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

	encoding := audio.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100, Bitrate: 0}

	var (
		tracks []catalog.Track
		length time.Duration
	)

	for disc, songs := range discs {
		for i, song := range songs {
			tracks = append(tracks, catalog.Track{
				Source: source.LocalKey, Ref: fmt.Sprintf("/music/oknotok/%d-%02d.flac", disc+1, i+1), Title: song.title,
				Artist: "Radiohead", Album: "OK Computer OKNOTOK 1997 2017", AlbumRef: boardDiscsRef, Format: encoding,
				Year: 2017, Disc: disc + 1, Number: i + 1, Duration: song.length,
			})
			length += song.length
		}
	}

	album := catalog.Album{
		Source: source.LocalKey, Ref: boardDiscsRef, Title: "OK Computer OKNOTOK 1997 2017", Artist: "Radiohead",
		Genre: "Art rock", Year: 2017, Tracks: len(tracks), Duration: length,
	}

	return loadedAlbumDetail(t, &album, tracks, layout.PanelHeight(36))
}
