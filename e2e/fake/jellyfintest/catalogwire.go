// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfintest

// Item is one item on the server: a track, an album, an artist, a playlist or an entry of a
// playlist, which may be a video. A field that an item's kind does not have is empty.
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
	// request's fields include it. It is text so that an odd date cannot fail the whole response.
	DateCreated string `json:"DateCreated"`
	// Type is the item's kind, such as Audio for a track or MusicVideo for a video. Every listing
	// sends it.
	Type string `json:"Type"`
	// Artists names a track's artists.
	Artists []string `json:"Artists"`
	// Genres lists the item's genres, when the request's fields include them.
	Genres []string `json:"Genres"`
	// MediaStreams lists the streams of a track's file, when the request's fields include them.
	MediaStreams []MediaStream `json:"MediaStreams"`
	// ArtistItems are a track's artists, with the IDs of their artist items.
	ArtistItems []NameID `json:"ArtistItems"`
	// AlbumArtists are the album artists of a track or an album, with the IDs of their artist
	// items.
	AlbumArtists []NameID `json:"AlbumArtists"`
	// RunTimeTicks is the length in ticks of 100 nanoseconds. An album's length is the sum of its
	// tracks' lengths.
	RunTimeTicks int64 `json:"RunTimeTicks"`
	// CumulativeRunTimeTicks is a playlist's length in ticks of 100 nanoseconds. It is 0 unless
	// the request's fields include it.
	CumulativeRunTimeTicks int64 `json:"CumulativeRunTimeTicks"`
	// ChildCount is how many entries a playlist has. It is 0 unless the request's fields include
	// it.
	ChildCount int `json:"ChildCount"`
	// IndexNumber is a track's number on its disc, or 0.
	IndexNumber int `json:"IndexNumber"`
	// ParentIndexNumber is a track's disc number, or 0.
	ParentIndexNumber int `json:"ParentIndexNumber"`
	// ProductionYear is the release year, or 0.
	ProductionYear int `json:"ProductionYear"`
	// AlbumCount is how many albums an artist has. The server counts them only for a request
	// whose fields include the item counts, and it is 0 in every other response.
	AlbumCount int `json:"AlbumCount"`
}

// NameID names an artist together with the ID of its artist item, as [Item] lists an item's
// artists.
//
//nolint:tagliatelle // The Jellyfin wire format uses PascalCase.
type NameID struct {
	// ID identifies the artist item.
	ID string `json:"Id"`
	// Name is the artist's name.
	Name string `json:"Name"`
}

// MediaStream is one stream of a track's file, as [Item] lists them.
//
//nolint:tagliatelle // The Jellyfin wire format uses PascalCase.
type MediaStream struct {
	// Type is the kind of stream, such as Audio or Lyric.
	Type string `json:"Type"`
	// Codec is the stream's codec, such as "flac", or "".
	Codec string `json:"Codec"`
	// BitDepth is the number of bits per sample, or 0.
	BitDepth int `json:"BitDepth"`
	// SampleRate is the number of samples per second, or 0.
	SampleRate int `json:"SampleRate"`
	// BitRate is the stream's bitrate in bits per second, or 0. When an audio file's stream has
	// no bitrate of its own, the server gives the file's average. A FLAC file's stream has none.
	BitRate int `json:"BitRate"`
}
