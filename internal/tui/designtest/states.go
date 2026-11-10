// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// BoardTrack is a track as a board lists it.
type BoardTrack struct {
	// Title is the track title.
	Title string
	// Length is the track length.
	Length time.Duration
}

// The tracks every board's queue holds.
const (
	// BoardArtist is the artist of the boards' tracks.
	BoardArtist = "Massive Attack"
	// BoardAlbum is the album of the boards' tracks.
	BoardAlbum = "Mezzanine"
	// BoardAir is Air, an artist of the Queue, Artists and Tracks boards.
	BoardAir = "Air"
	// BoardPortishead is Portishead, an artist of the Queue, Artists and Tracks boards.
	BoardPortishead = "Portishead"
	// BoardMoonSafari is Air's Moon Safari, an album of the Queue and Tracks boards.
	BoardMoonSafari = "Moon Safari"
	// BoardYear is the year of the boards' tracks.
	BoardYear = 1998
	// BoardVolume is the volume the boards' players show.
	BoardVolume = 0.72
)

// State returns the sample playback state the design boards show: thirteen tracks from the
// local files. The first, Dissolved Girl, is playing and repeat all is on.
//
// Returns:
//   - playback.State: the state.
//
//nolint:mnd // The lengths are the boards' data.
func State() playback.State {
	// tracks lists the Mezzanine album tracks the design boards show, in queue order.
	tracks := []BoardTrack{
		{"Dissolved Girl", MinSec(6, 5)},
		{"Man Next Door", MinSec(5, 55)},
		{"Black Milk", MinSec(6, 20)},
		{"Mezzanine", MinSec(5, 54)},
		{"Group Four", MinSec(8, 13)},
		{"(Exchange)", MinSec(4, 12)},
		{"Glory Box", MinSec(5, 6)},
		{"Roads", MinSec(5, 5)},
		{"Sour Times", MinSec(4, 11)},
		{"La femme d’argent", MinSec(7, 11)},
		{"Sexy Boy", MinSec(4, 58)},
		{"Kelly Watch the Stars", MinSec(3, 44)},
		{"All I Need", MinSec(4, 28)},
	}

	queued := make([]queue.Entry, 0, len(tracks))
	for i, track := range tracks {
		queued = append(queued, queue.Entry{ID: uint64(i + 1), Item: localItem(&track)})
	}

	return playing(queued, 1)
}

// HistoryState returns the sample playback state of the full layout boards: the design state
// with the five Mezzanine tracks played before Dissolved Girl, which the Up next panel lists dim
// and the sidebar counts in the queue.
//
// Returns:
//   - playback.State: the state.
//
//nolint:mnd // The lengths are the boards' data.
func HistoryState() playback.State {
	// played lists the tracks before the current one, in queue order.
	played := []BoardTrack{
		{"Angel", MinSec(6, 18)},
		{"Risingson", MinSec(4, 58)},
		{"Teardrop", MinSec(5, 29)},
		{"Inertia Creeps", MinSec(5, 56)},
		{"Exchange", MinSec(4, 11)},
	}

	st := State()
	queued := make([]queue.Entry, 0, len(played)+len(st.Queue))

	for i := range played {
		queued = append(queued, queue.Entry{ID: 0, Item: localItem(&played[i])})
	}

	queued = append(queued, st.Queue...)
	for i := range queued {
		queued[i].ID = uint64(i + 1)
	}

	st.Queue = queued
	st.Current = uint64(len(played) + 1)

	return st
}

// ServerState returns the history state played from the Navidrome server, as the boards whose
// Now playing panel names it show.
//
// Returns:
//   - playback.State: the state.
func ServerState() playback.State {
	st := HistoryState()

	for i := range st.Queue {
		st.Queue[i].Item.Source = ServerKey
	}

	return st
}

// localItem returns a board's track as an item of the local files, by Massive Attack on
// Mezzanine.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - queue.Item: the item, with no Ref.
func localItem(track *BoardTrack) queue.Item {
	return queue.Item{
		Source: source.LocalKey, Ref: "", Title: track.Title, Artist: BoardArtist, Album: BoardAlbum, AlbumRef: "",
		Genre: "", From: catalog.Origin{}, Format: audio.Format{}, Gain: audio.Gain{}, Year: BoardYear, Disc: 0,
		Number: 0, TrackCount: 0, Duration: track.Length,
	}
}

// playing returns the state of a queue whose entry with ID current plays, with repeat all on. It
// plays two minutes and seven seconds into the six-minute Dissolved Girl, as the boards' players
// show it.
//
// Parameters:
//   - queued: the queue.
//   - current: the ID of the playing entry.
//
// Returns:
//   - playback.State: the state.
//
//nolint:mnd // The position and the length are the boards' data.
func playing(queued []queue.Entry, current uint64) playback.State {
	return playback.State{
		Err: nil, StreamTitle: "", Queue: queued, Stream: audio.Live{}, Gain: replaygain.Applied{},
		Version: 0, QueueVersion: 0, Seeks: 0, Current: current, Position: MinSec(2, 7),
		Duration: MinSec(6, 5), Volume: BoardVolume, Status: playback.StatusPlaying, Repeat: queue.RepeatAll,
		Shuffle:      false,
		Reconnecting: false, Loading: false, Output: output.Device{Backend: "", Format: "", SampleRate: 0},
	}
}
