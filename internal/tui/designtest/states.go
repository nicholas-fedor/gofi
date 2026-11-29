// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// BoardTrack is a track as a board lists it.
type BoardTrack struct {
	// Title is the track title.
	Title string
	// Length is the track length.
	Length time.Duration
}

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

// The track the Now playing board shows. It is Dissolved Girl, track 6 of the 11 on Mezzanine. It
// is a 16-bit FLAC at 44.1 kHz and 1,011 kbps. It plays at its album gain of −7.1 dB with a peak
// of 0.98.
const (
	// nowPlayingCodec is the track's codec.
	nowPlayingCodec = "FLAC"
	// nowPlayingBits is the track's bit depth.
	nowPlayingBits = 16
	// nowPlayingRate is the track's sample rate, and the audio output's.
	nowPlayingRate = 44100
	// nowPlayingKbps is the track's bitrate.
	nowPlayingKbps = 1011
	// nowPlayingNumber is the track's number on the album.
	nowPlayingNumber = 6
	// nowPlayingCount is how many tracks the album holds.
	nowPlayingCount = 11
	// nowPlayingGain is the album gain the track plays at.
	nowPlayingGain = -7.1
	// nowPlayingPeak is the album's peak.
	nowPlayingPeak = 0.98
)

// QueueFavorites names the entries the Queue board marks as favorites.
var QueueFavorites = []string{"Black Milk", "Glory Box", "Kelly Watch the Stars"}

// NowPlayingOutput is the audio output of the Now playing board: ALSA's default device at
// 44.1 kHz, sent float32 samples.
var NowPlayingOutput = output.Device{Backend: "ALSA default", Format: "float32", SampleRate: nowPlayingRate}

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
		{"Angel", BoardArtist, BoardAlbum, MinSec(6, 18)},
		{"Risingson", BoardArtist, BoardAlbum, MinSec(4, 58)},
		{"Teardrop", BoardArtist, BoardAlbum, MinSec(5, 29)},
		{"Inertia Creeps", BoardArtist, BoardAlbum, MinSec(5, 56)},
		{"Exchange", BoardArtist, BoardAlbum, MinSec(4, 11)},
		{"Dissolved Girl", BoardArtist, BoardAlbum, MinSec(6, 5)},
		{"Man Next Door", BoardArtist, BoardAlbum, MinSec(5, 55)},
		{"Black Milk", BoardArtist, BoardAlbum, MinSec(6, 20)},
		{"Mezzanine", BoardArtist, BoardAlbum, MinSec(5, 54)},
		{"Group Four", BoardArtist, BoardAlbum, MinSec(8, 13)},
		{"(Exchange)", BoardArtist, BoardAlbum, MinSec(4, 12)},
		{"Glory Box", BoardPortishead, "Dummy", MinSec(5, 6)},
		{"Roads", BoardPortishead, "Dummy", MinSec(5, 5)},
		{"Sour Times", BoardPortishead, "Dummy", MinSec(4, 11)},
		{"La femme d’argent", BoardAir, BoardMoonSafari, MinSec(7, 11)},
		{"Sexy Boy", BoardAir, BoardMoonSafari, MinSec(4, 58)},
		{"Kelly Watch the Stars", BoardAir, BoardMoonSafari, MinSec(3, 44)},
		{"All I Need", BoardAir, BoardMoonSafari, MinSec(4, 28)},
	}

	queued := make([]queue.Entry, 0, len(tracks))
	for i, track := range tracks {
		queued = append(queued, queue.Entry{ID: uint64(QueueFirstID + i), Item: queue.Item{
			Source: ServerKey, Ref: "song-" + strconv.Itoa(i+1), Title: track.title, Artist: track.artist,
			Album: track.album, AlbumRef: "", Genre: "", From: catalog.Origin{}, Format: audio.Format{},
			Gain: audio.Gain{}, Year: BoardYear, Disc: 0, Number: 0, TrackCount: 0, Duration: track.length,
		}})
	}

	return playing(queued, uint64(QueueFirstID+QueuePlaying))
}

// NowPlayingState returns the playback state of the Now playing board. It is the server state
// playing Dissolved Girl, track 6 of the 11 on Mezzanine. The track is a 16-bit FLAC at 44.1 kHz
// and 1,011 kbps. It plays at its album gain of −7.1 dB with a peak of 0.98.
//
// Returns:
//   - playback.State: the state.
func NowPlayingState() playback.State {
	st := ServerState()
	item := &st.Queue[st.Index()].Item

	item.Format = audio.Format{
		Codec: nowPlayingCodec, BitDepth: nowPlayingBits, SampleRate: nowPlayingRate, Bitrate: nowPlayingKbps,
	}
	item.Number, item.TrackCount = nowPlayingNumber, nowPlayingCount
	st.Gain = replaygain.Applied{
		DB: nowPlayingGain, Peak: nowPlayingPeak, Source: replaygain.SourceAlbum, Limited: false,
	}

	return st
}

// ScrobbleReport returns a report of the play on now in st, with both services linked and on.
// ListenBrainz comes first, as the scrobbler lists them.
//
// Parameters:
//   - st: the playback state, which names the play on now.
//   - listenBrainz: how the play stands with ListenBrainz.
//   - lastfm: how the play stands with Last.fm.
//
// Returns:
//   - *scrobble.Report: the report.
func ScrobbleReport(st *playback.State, listenBrainz, lastfm scrobble.PlayState) *scrobble.Report {
	return &scrobble.Report{Stream: st.StreamTitle, Entry: st.Current, Services: []scrobble.ServiceReport{
		{
			Service: scrobble.ListenBrainz, Queued: 0, Play: listenBrainz, Linked: true, On: true, Failing: false,
			Refused: false,
		},
		{Service: scrobble.Lastfm, Queued: 0, Play: lastfm, Linked: true, On: true, Failing: false, Refused: false},
	}}
}

// Scrobbled returns the Now playing board's report: the play on now in st sent to both services.
//
// Parameters:
//   - st: the playback state, which names the play on now.
//
// Returns:
//   - *scrobble.Report: the report.
func Scrobbled(st *playback.State) *scrobble.Report {
	return ScrobbleReport(st, scrobble.PlaySent, scrobble.PlaySent)
}
