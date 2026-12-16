// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
	"github.com/nicholas-fedor/gofi/internal/playback/sleep"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// The album detail board and the panel the detail draws in on it.
const (
	// DetailBoard is the frame of the album detail board.
	DetailBoard = "album-detail-120x36.txt"
	// DetailCursor is the track the board's cursor is on, Man Next Door.
	DetailCursor = 6
	// detailPlaying is the place of Dissolved Girl, the board's playing track, among its tracks.
	detailPlaying = 5
	// detailPanelCol is the left column of the album panel on the board.
	detailPanelCol = 24
	// detailPanelRow is the top row of the album panel on the board.
	detailPanelRow = 1
	// detailPanelWidth is the width of the album panel on the board.
	detailPanelWidth = 96
	// detailPanelHeight is the height of the album panel on the board.
	detailPanelHeight = 29
	// detailGenre is the genre of the board's album.
	detailGenre = "Trip hop"
	// detailTracks is the board album's track count.
	detailTracks = 11
)

// DetailPanel returns the album panel's area on the album detail board.
//
// Returns:
//   - layout.Rect: the panel, including its border.
func DetailPanel() layout.Rect {
	return layout.Rect{Col: detailPanelCol, Row: detailPanelRow, Width: detailPanelWidth, Height: detailPanelHeight}
}

// DetailAlbum returns the album of the album detail board, as the local files list it.
//
// Returns:
//   - catalog.Album: Mezzanine.
//
//nolint:mnd // The length is the board's data.
func DetailAlbum() catalog.Album {
	return catalog.Album{
		Added: time.Time{}, Source: source.LocalKey, Ref: "mezzanine", Title: designtest.BoardAlbum,
		SortTitle: "",
		Artist:    designtest.BoardArtist, ArtistRef: "", Genre: detailGenre, Year: designtest.BoardYear,
		Tracks: detailTracks, Duration: designtest.MinSec(63, 23),
	}
}

// DetailTracks returns the tracks of the album detail board. They are Mezzanine's tracks as the
// Artists board lists them, in 16-bit FLAC at 44.1 kHz. Each has its position as its Ref, such as
// "mezzanine/06" for Dissolved Girl.
//
// Returns:
//   - []catalog.Track: the tracks, in album order.
//
//nolint:mnd // The format is the board's data.
func DetailTracks() []catalog.Track {
	tracks := MezzanineTracks()

	for i := range tracks {
		tracks[i].Ref = fmt.Sprintf("mezzanine/%02d", i+1)
		tracks[i].Genre = detailGenre
		tracks[i].Format = audio.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100, Bitrate: 0}
	}

	return tracks
}

// DetailPlayback returns a playback state whose current item is the album detail board's playing
// track, Dissolved Girl, played from the source with key.
//
// Parameters:
//   - key: the key of the source the item plays from.
//
// Returns:
//   - playback.State: the state.
//
//nolint:mnd // The position, the length and the volume are the board's data.
func DetailPlayback(key string) playback.State {
	item := queue.ItemOf(DetailTracks()[detailPlaying])

	item.Source = key

	return playback.State{
		Err: nil, StreamTitle: "", StreamArt: "", Queue: []queue.Entry{{ID: 1, Item: item}}, Stream: audio.Live{},
		Gain: replaygain.Applied{}, Version: 0, QueueVersion: 0, Seeks: 0, Current: 1,
		Position: designtest.MinSec(2, 7), Duration: designtest.MinSec(6, 5), Volume: 0.72,
		Status: playback.StatusPlaying, Repeat: queue.RepeatAll,
		Shuffle: false, Muted: false, Reconnecting: false, Loading: false,
		Sleep:  sleep.Timer{At: time.Time{}, TrackEnd: false},
		Output: output.Device{Backend: "", Format: "", SampleRate: 0},
	}
}
