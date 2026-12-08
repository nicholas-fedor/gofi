// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonictest

// Album is one album on the server, as the ID3 browse and search calls describe it.
type Album struct {
	// ID identifies the album on the server.
	ID string `json:"id"`
	// Name is the album title.
	Name string `json:"name"`
	// Artist is the album artist.
	Artist string `json:"artist"`
	// ArtistID identifies the album artist, or "" when the server does not say.
	ArtistID string `json:"artistId"`
	// Genre is the album's genre, or "".
	Genre string `json:"genre"`
	// Created is when the server added the album in ISO 8601, or "". It stays text so that a
	// server's odd date cannot fail the whole response.
	Created string `json:"created"`
	// Year is the release year, or 0.
	Year int `json:"year"`
	// SongCount is how many songs the album holds.
	SongCount int `json:"songCount"`
	// Duration is the album's length in seconds.
	Duration int `json:"duration"`
	// PlayCount is how many times the album was played, or 0 when the server does not say.
	PlayCount int `json:"playCount"`
}

// catalogArtist is one artist on the server, as search3 and getArtists describe it.
type catalogArtist struct {
	// ID identifies the artist on the server.
	ID string `json:"id"`
	// Name is the artist's name.
	Name string `json:"name"`
	// AlbumCount is how many albums the server holds by the artist, or 0 when it does not say.
	AlbumCount int `json:"albumCount"`
}

// Song is one track on the server.
type Song struct {
	// ReplayGain is the song's loudness data, from OpenSubsonic servers.
	ReplayGain ReplayGain `json:"replayGain"`
	// ID identifies the song on the server.
	ID string `json:"id"`
	// Title is the track title.
	Title string `json:"title"`
	// Album is the album title.
	Album string `json:"album"`
	// AlbumID identifies the song's album on the server, as the album listings name it, or "".
	AlbumID string `json:"albumId"`
	// Artist is the track artist.
	Artist string `json:"artist"`
	// DisplayAlbumArtist is the album artist, from OpenSubsonic servers.
	DisplayAlbumArtist string `json:"displayAlbumArtist"`
	// Genre is the genre, or "".
	Genre string `json:"genre"`
	// Suffix is the file extension, such as "flac".
	Suffix string `json:"suffix"`
	// ContentType is the file's media type.
	ContentType string `json:"contentType"`
	// Created is when the server added the song in ISO 8601.
	Created string `json:"created"`
	// Size is the file size in bytes.
	Size int64 `json:"size"`
	// Duration is the length in seconds.
	Duration int `json:"duration"`
	// Track is the track number, or 0.
	Track int `json:"track"`
	// DiscNumber is the disc number, or 0.
	DiscNumber int `json:"discNumber"`
	// Year is the release year, or 0.
	Year int `json:"year"`
	// BitDepth is the number of bits per sample, from OpenSubsonic servers, or 0.
	BitDepth int `json:"bitDepth"`
	// SamplingRate is the number of samples per second, from OpenSubsonic servers, or 0.
	SamplingRate int `json:"samplingRate"`
	// BitRate is the file's bitrate in kilobits per second, or 0.
	BitRate int `json:"bitRate"`
}

// ReplayGain is a song's loudness data, as OpenSubsonic servers send it. Each value is nil when
// the server leaves it out. The baseGain field is not read. It is the Opus header's output gain,
// which the decoder already applies. The fallbackGain field is not read either, because gofi's
// own audio.replaygain_fallback setting covers songs without gains.
type ReplayGain struct {
	// TrackGain is the track gain in dB.
	TrackGain *float64 `json:"trackGain,omitempty"`
	// AlbumGain is the album gain in dB.
	AlbumGain *float64 `json:"albumGain,omitempty"`
	// TrackPeak is the track peak, where 1 is full scale.
	TrackPeak *float64 `json:"trackPeak,omitempty"`
	// AlbumPeak is the album peak, where 1 is full scale.
	AlbumPeak *float64 `json:"albumPeak,omitempty"`
}
