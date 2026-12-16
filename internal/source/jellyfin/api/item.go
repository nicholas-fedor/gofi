// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// Item is one item on the server: a track, an album, an artist, a playlist or an entry of a
// playlist, which may be a video. Fields an item's kind does not have are empty.
//
//nolint:tagliatelle // The Jellyfin wire format uses PascalCase.
type Item struct {
	// NormalizationGain is a track's gain in dB to the ReplayGain reference of -18 LUFS, or nil
	// when the server has none. It comes from the ReplayGain tags or the server's own loudness
	// scan. The server sends no peaks.
	NormalizationGain *float64 `json:"NormalizationGain"`
	// AlbumNormalizationGain is the gain of a track's album, or nil. Servers released from 2026
	// send it.
	AlbumNormalizationGain *float64 `json:"AlbumNormalizationGain"`
	// ID identifies the item.
	ID string `json:"Id"`
	// Name is the track or album title, or the artist's name.
	Name string `json:"Name"`
	// SortName is the name the server sorts the item under, when the request lists the SortName
	// field, or "".
	SortName string `json:"SortName"`
	// PlaylistItemID identifies a playlist's entry, for removing or moving it. It is "" for an
	// item that is not listed as a playlist's entry.
	PlaylistItemID string `json:"PlaylistItemId"`
	// Album is a track's album title.
	Album string `json:"Album"`
	// AlbumID identifies a track's album item, or "".
	AlbumID string `json:"AlbumId"`
	// AlbumArtist is the first album artist of a track or an album.
	AlbumArtist string `json:"AlbumArtist"`
	// Container is a track's file format, such as "flac". It can also list the formats the file
	// may be, such as "mov,mp4,m4a".
	Container string `json:"Container"`
	// DateCreated is when the server added the item in ISO 8601. The server sends it when the
	// request lists the field. It stays text so that an odd date cannot fail the whole response.
	DateCreated string `json:"DateCreated"`
	// Type is the item's kind, such as Audio for a track or MusicVideo for a video. Every listing
	// sends it.
	Type string `json:"Type"`
	// Artists names a track's artists.
	Artists []string `json:"Artists"`
	// Genres are the item's genres, when the request lists the field.
	Genres []string `json:"Genres"`
	// MediaStreams are the streams of a track's file, when the request lists the field.
	MediaStreams []MediaStream `json:"MediaStreams"`
	// ArtistItems are a track's artists, with the IDs of their artist items.
	ArtistItems []NameID `json:"ArtistItems"`
	// AlbumArtists are the album artists of a track or an album, with the IDs of their artist
	// items. An ID selects that artist's albums in [Client.Albums].
	AlbumArtists []NameID `json:"AlbumArtists"`
	// RunTimeTicks is the length in ticks of 100 nanoseconds. An album's is the sum of its tracks'
	// lengths.
	RunTimeTicks int64 `json:"RunTimeTicks"`
	// CumulativeRunTimeTicks is a playlist's length in ticks of 100 nanoseconds. It is 0 unless
	// the request lists the field.
	CumulativeRunTimeTicks int64 `json:"CumulativeRunTimeTicks"`
	// ChildCount is how many entries a playlist has. It is 0 unless the request lists the field.
	ChildCount int `json:"ChildCount"`
	// IndexNumber is a track's number on its disc, or 0.
	IndexNumber int `json:"IndexNumber"`
	// ParentIndexNumber is a track's disc number, or 0.
	ParentIndexNumber int `json:"ParentIndexNumber"`
	// ProductionYear is the release year, or 0.
	ProductionYear int `json:"ProductionYear"`
	// AlbumCount is how many albums an artist has, or 0. The server counts them only for a
	// request that includes item counts, so most responses give 0.
	AlbumCount int `json:"AlbumCount"`
}

// Added returns when the server added the item.
//
// Returns:
//   - [time.Time]: the time, or the zero time when the response does not say or sends a date
//     that is not RFC 3339.
func (it *Item) Added() time.Time {
	added, err := time.Parse(time.RFC3339Nano, it.DateCreated)
	if err != nil {
		return time.Time{}
	}

	return added
}

// AlbumArtistID returns the ID of a track's album artist, as the artist listings name it: the
// first of its album artists, or else the first of its artists.
//
// Returns:
//   - string: the ID, or "" when the server names none.
func (it *Item) AlbumArtistID() string {
	for _, artists := range [][]NameID{it.AlbumArtists, it.ArtistItems} {
		if len(artists) > 0 && artists[0].ID != "" {
			return artists[0].ID
		}
	}

	return ""
}

// AudioStream returns the first audio stream of a track's file.
//
// Returns:
//   - MediaStream: the stream, or the zero stream when the response lists none.
func (it *Item) AudioStream() MediaStream {
	for _, stream := range it.MediaStreams {
		if stream.Type == streamAudio {
			return stream
		}
	}

	return MediaStream{}
}

// Codec names a track's codec in upper case, such as FLAC. It is the audio stream's codec.
// When the response lists no streams and the container is one format, it is the container.
//
// Returns:
//   - string: the name, or "" when unknown.
func (it *Item) Codec() string {
	if codec := it.AudioStream().Codec; codec != "" {
		return strings.ToUpper(codec)
	}

	if strings.Contains(it.Container, ",") {
		return ""
	}

	return strings.ToUpper(it.Container)
}

// Genre returns the item's first genre.
//
// Returns:
//   - string: the genre, or "" when the response names none.
func (it *Item) Genre() string {
	if len(it.Genres) == 0 {
		return ""
	}

	return it.Genres[0]
}

// Kbps returns a track's bitrate from its audio stream in kilobits per second. It rounds to the
// nearest kilobit.
//
// Returns:
//   - int: the bitrate, or 0 when the response lists no audio stream or its stream names none.
func (it *Item) Kbps() int {
	bps := it.AudioStream().BitRate
	if bps <= 0 {
		return 0
	}

	// The bits past the whole kilobits round up from half a kilobit. Rounding them alone adds
	// nothing to the bitrate, which can be the largest int a server sends.
	return bps/bitsPerKilobit + bps%bitsPerKilobit/(bitsPerKilobit/halfRound)
}

// Length returns the item's length. An album's is the sum of its tracks' lengths.
//
// Returns:
//   - [time.Duration]: the length, or 0 when unknown, negative or too long for a duration.
func (it *Item) Length() time.Duration {
	length, ok := audio.FrameTime(it.RunTimeTicks, ticksPerSecond)
	if !ok {
		return 0
	}

	return length
}
