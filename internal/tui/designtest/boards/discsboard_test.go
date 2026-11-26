// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"fmt"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// The sample data of the Navidrome Playlists board and the two-disc album board.
const (
	// boardServerPlaylists is how many playlists the boards' Navidrome server lists.
	boardServerPlaylists = playlists.ServerPlaylists
	// boardDiscsRef is the Ref of OK Computer OKNOTOK 1997 2017, the two-disc album board's album.
	boardDiscsRef = "al-oknotok"
)

// discsBoard builds the two-disc album board, with OK Computer OKNOTOK's detail over the Albums
// board.
//
// The detail opens as a search asks, with its tracks landed and the cursor on the first.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func discsBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	album, tracks := discsAlbum()

	srcs := designSources()
	srcs[0] = designSource(&library.AlbumsBrowser{
		Listing: library.BoardAlbums(), Total: library.AlbumsCount, Tracks: tracks,
	}, source.LocalKey, localName, "", srcs[0].Sorts, source.StatusConnected)

	r := openBoard(t, board, width, height, designConfig(t, srcs))
	countServer(r)
	r.Send(panelview.OpenAlbumMsg{Album: album})

	return r
}

// discsAlbum returns OK Computer OKNOTOK 1997 2017 as the two-disc album board shows it, with the
// twelve tracks of its first disc and the eleven of its second, in FLAC at 16 bits and 44.1 kHz.
//
// Returns:
//   - catalog.Album: the album.
//   - []catalog.Track: its tracks, in album order.
func discsAlbum() (catalog.Album, []catalog.Track) {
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

	return album, tracks
}
