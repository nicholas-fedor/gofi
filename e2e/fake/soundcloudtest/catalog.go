// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloudtest

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// Track is one track of the fake's catalog.
type Track struct {
	// Title is the track's title.
	Title string
	// User is the uploader's username.
	User string
	// Access is the account's access to the track: playable, preview or blocked.
	Access string
	// Streams are the transcodings /streams names, by the names of their fields.
	Streams []string
	// ID is the track's number, which its URN ends with.
	ID int
	// Artwork reports whether the track has its own artwork, rather than its uploader's avatar.
	Artwork bool
}

// playlist is one playlist of the account in the fake.
type playlist struct {
	// Created is when the playlist was created.
	Created time.Time
	// Modified is when the playlist last changed.
	Modified time.Time
	// Title is the playlist's title.
	Title string
	// Tracks are the IDs of its tracks, in order.
	Tracks []int
	// ID is the playlist's number, which its URN ends with.
	ID int
}

// The transcodings of the streams answer, by their field names.
const (
	// StreamAAC is AAC at 160 kbit/s over HLS, in fragmented MP4.
	StreamAAC = "hls_aac_160_url"
	// StreamAAC96 is AAC at 96 kbit/s over HLS, in fragmented MP4.
	StreamAAC96 = "hls_aac_96_url"
	// StreamPreview is the 30-second MP3 preview.
	StreamPreview = "preview_mp3_128_url"
	// StreamDRM is AAC over HLS whose playlist names a DRM key, under the hls_aac_160_url field.
	StreamDRM = "drm"
)

// The track access levels.
const (
	// AccessPlayable is a track the account plays in full.
	AccessPlayable = "playable"
	// AccessPreview is a track the account may preview alone.
	AccessPreview = "preview"
	// AccessBlocked is a track the account may not stream.
	AccessBlocked = "blocked"
)

// The catalog's tracks, by ID, which tests name.
const (
	// NightDrive plays through AAC at 160 kbit/s, with AAC at 96 kbit/s beside it.
	NightDrive = 1
	// MorningLight plays through AAC at 96 kbit/s alone, as LowAAC does.
	MorningLight = 2
	// OnlyAAC plays through AAC at 160 kbit/s alone.
	OnlyAAC = 3
	// LowAAC plays through AAC at 96 kbit/s alone.
	LowAAC = 4
	// Teaser is a preview alone.
	Teaser = 5
	// LockedAway is blocked for the account.
	LockedAway = 6
	// Sealed streams with a DRM key alone.
	Sealed = 7
	// OlderMix is the account's repost.
	OlderMix = 8
)

// The catalog's playlists, by ID.
const (
	// RoadTrip holds the first three tracks.
	RoadTrip = 101
	// LateNight holds the low AAC track and the sealed one.
	LateNight = 102
	// Empty holds nothing.
	Empty = 103
)

// Catalog returns the fake's tracks, by ID.
//
// Returns:
//   - []Track: the tracks, in ID order.
func Catalog() []Track {
	return []Track{
		{
			Title: "Night Drive", User: "coastals", Access: AccessPlayable, Streams: []string{StreamAAC, StreamAAC96},
			ID: NightDrive, Artwork: true,
		},
		{
			Title: "Morning Light", User: "coastals", Access: AccessPlayable,
			Streams: []string{StreamAAC96}, ID: MorningLight, Artwork: true,
		},
		{
			Title: "Only AAC", User: "duskline", Access: AccessPlayable, Streams: []string{StreamAAC}, ID: OnlyAAC,
			Artwork: false,
		},
		{
			Title: "Low AAC", User: "duskline", Access: AccessPlayable, Streams: []string{StreamAAC96}, ID: LowAAC,
			Artwork: true,
		},
		{
			Title: "Teaser", User: "label", Access: AccessPreview, Streams: []string{StreamPreview}, ID: Teaser,
			Artwork: true,
		},
		{Title: "Locked Away", User: "label", Access: AccessBlocked, Streams: nil, ID: LockedAway, Artwork: true},
		{
			Title: "Sealed", User: "label", Access: AccessPlayable, Streams: []string{StreamDRM}, ID: Sealed,
			Artwork: true,
		},
		{
			Title: "Older Mix", User: "nick", Access: AccessPlayable, Streams: []string{StreamAAC}, ID: OlderMix,
			Artwork: true,
		},
	}
}

// playlists returns the account's playlists.
//
// Road Trip was made first and changed last. Late Night was made last.
//
// Returns:
//   - []playlist: the playlists, in the order the API lists them.
//
//nolint:mnd // The dates are the fake's data.
func playlists() []playlist {
	day := func(month time.Month, n int) time.Time { return time.Date(2026, month, n, 10, 0, 0, 0, time.UTC) }

	return []playlist{
		{
			Title: "Road Trip", Tracks: []int{NightDrive, MorningLight, OnlyAAC}, ID: RoadTrip,
			Created: day(time.January, 1), Modified: day(time.March, 1),
		},
		{
			Title: "Late Night", Tracks: []int{LowAAC, Sealed}, ID: LateNight, Created: day(time.February, 1),
			Modified: day(time.February, 2),
		},
		{Title: "Empty", Tracks: nil, ID: Empty, Created: day(time.January, 15), Modified: day(time.January, 15)},
	}
}

// likes returns the IDs of the account's liked tracks, newest first.
//
// Returns:
//   - []int: the IDs.
func likes() []int {
	return []int{NightDrive, MorningLight, Teaser, LockedAway}
}

// reposts returns the IDs of the account's reposted tracks.
//
// Returns:
//   - []int: the IDs.
func reposts() []int {
	return []int{OlderMix}
}

// TrackURN returns a track's URN.
//
// Parameters:
//   - id: the track's ID.
//
// Returns:
//   - string: such as soundcloud:tracks:1.
func TrackURN(id int) string {
	return "soundcloud:tracks:" + strconv.Itoa(id)
}

// PlaylistURN returns a playlist's URN.
//
// Parameters:
//   - id: the playlist's ID.
//
// Returns:
//   - string: such as soundcloud:playlists:101.
func PlaylistURN(id int) string {
	return "soundcloud:playlists:" + strconv.Itoa(id)
}

// trackByURN finds a track of the catalog by its URN.
//
// Parameters:
//   - urn: the URN.
//
// Returns:
//   - Track: the track.
//   - bool: whether the catalog has it.
func trackByURN(urn string) (Track, bool) {
	all := Catalog()

	at := slices.IndexFunc(all, func(track Track) bool { return TrackURN(track.ID) == urn })
	if at < 0 {
		return Track{}, false
	}

	return all[at], true
}

// playlistByURN finds one of the account's playlists by its URN.
//
// Parameters:
//   - urn: the URN.
//
// Returns:
//   - playlist: the playlist.
//   - bool: whether the account has it.
func playlistByURN(urn string) (playlist, bool) {
	all := playlists()

	at := slices.IndexFunc(all, func(list playlist) bool { return PlaylistURN(list.ID) == urn })
	if at < 0 {
		return playlist{}, false
	}

	return all[at], true
}

// matches reports whether a search query matches a text, ignoring case.
//
// Parameters:
//   - text: the text.
//   - query: the query.
//
// Returns:
//   - bool: whether text holds query.
func matches(text, query string) bool {
	return query != "" && strings.Contains(strings.ToLower(text), strings.ToLower(query))
}
