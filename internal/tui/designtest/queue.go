// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// queueTrack is a queue entry as the Queue board lists it.
type queueTrack struct {
	// title is the track title.
	title string
	// artist is the track artist.
	artist string
	// album is the album name.
	album string
	// length is the track length.
	length time.Duration
}

// The server the boards list, and the Queue board's geometry.
const (
	// ServerKey is the key of the Navidrome server the loading, failure and Queue boards list.
	ServerKey = "subsonic:3"
	// QueueBoard is the file name of the Queue board's frame.
	QueueBoard = "queue-120x36.txt"
	// QueuePlaying is the position of Dissolved Girl, the entry the Queue board plays.
	QueuePlaying = 5
	// QueueCursor is the position of Black Milk, the entry the Queue board highlights.
	QueueCursor = 7
	// QueueFirstID is the ID of the Queue board's first entry. IDs differ from positions, so a
	// test catches one used for the other.
	QueueFirstID = 101
)

// QueueFavorites names the entries the Queue board marks as favorites.
var QueueFavorites = []string{"Black Milk", "Glory Box", "Kelly Watch the Stars"}

// QueueState returns the playback state the Queue board shows. It holds eleven Mezzanine tracks,
// three from Dummy and four from Moon Safari. All come from the Navidrome server the Now playing
// panel names. Dissolved Girl is playing and repeat all is on.
//
// Returns:
//   - playback.State: the state.
//
//nolint:mnd // The lengths are the board's data.
func QueueState() playback.State {
	// tracks lists the board's entries in play order.
	tracks := []queueTrack{
		{"Angel", boardArtist, boardAlbum, MinSec(6, 18)},
		{"Risingson", boardArtist, boardAlbum, MinSec(4, 58)},
		{"Teardrop", boardArtist, boardAlbum, MinSec(5, 29)},
		{"Inertia Creeps", boardArtist, boardAlbum, MinSec(5, 56)},
		{"Exchange", boardArtist, boardAlbum, MinSec(4, 11)},
		{"Dissolved Girl", boardArtist, boardAlbum, MinSec(6, 5)},
		{"Man Next Door", boardArtist, boardAlbum, MinSec(5, 55)},
		{"Black Milk", boardArtist, boardAlbum, MinSec(6, 20)},
		{"Mezzanine", boardArtist, boardAlbum, MinSec(5, 54)},
		{"Group Four", boardArtist, boardAlbum, MinSec(8, 13)},
		{"(Exchange)", boardArtist, boardAlbum, MinSec(4, 12)},
		{"Glory Box", boardPortishead, "Dummy", MinSec(5, 6)},
		{"Roads", boardPortishead, "Dummy", MinSec(5, 5)},
		{"Sour Times", boardPortishead, "Dummy", MinSec(4, 11)},
		{"La femme d’argent", boardAir, boardMoonSafari, MinSec(7, 11)},
		{"Sexy Boy", boardAir, boardMoonSafari, MinSec(4, 58)},
		{"Kelly Watch the Stars", boardAir, boardMoonSafari, MinSec(3, 44)},
		{"All I Need", boardAir, boardMoonSafari, MinSec(4, 28)},
	}

	queued := make([]queue.Entry, 0, len(tracks))
	for i, track := range tracks {
		queued = append(queued, queue.Entry{ID: uint64(QueueFirstID + i), Item: queue.Item{
			Source: ServerKey, Ref: "song-" + strconv.Itoa(i+1), Title: track.title, Artist: track.artist,
			Album: track.album, AlbumRef: "", Genre: "", From: catalog.Origin{}, Format: audio.Format{},
			Gain: audio.Gain{}, Year: boardYear, Disc: 0, Number: 0, TrackCount: 0, Duration: track.length,
		}})
	}

	return playing(queued, uint64(QueueFirstID+QueuePlaying))
}
