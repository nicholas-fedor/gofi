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
	// Artwork reports whether the track has artwork of its own. A track without it has only its
	// uploader's avatar.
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
	// streamAAC is AAC at 160 kbit/s over HLS, in fragmented MP4.
	streamAAC = "hls_aac_160_url"
	// streamAAC96 is AAC at 96 kbit/s over HLS, in fragmented MP4.
	streamAAC96 = "hls_aac_96_url"
	// streamPreview is the 30-second MP3 preview.
	streamPreview = "preview_mp3_128_url"
	// streamDRM is AAC over HLS whose playlist names a DRM key, under the hls_aac_160_url field.
	streamDRM = "drm"
)

// The track access levels.
const (
	// accessPlayable is a track the account plays in full.
	accessPlayable = "playable"
	// accessPreview is a track the account may preview alone.
	accessPreview = "preview"
	// accessBlocked is a track the account may not stream.
	accessBlocked = "blocked"
)

// The catalog's tracks, by ID, which tests name.
const (
	// NightDrive plays through AAC at 160 kbit/s, with AAC at 96 kbit/s beside it.
	NightDrive = 1
	// morningLight plays through AAC at 96 kbit/s alone, as LowAAC does.
	morningLight = 2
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
	// blank holds nothing.
	blank = 103
)

// Catalog returns the fake's tracks, by ID.
//
// Returns:
//   - []Track: the tracks, in ID order.
func Catalog() []Track {
	return []Track{
		{
			Title: "Night Drive", User: "coastals", Access: accessPlayable, Streams: []string{streamAAC, streamAAC96},
			ID: NightDrive, Artwork: true,
		},
		{
			Title: "Morning Light", User: "coastals", Access: accessPlayable,
			Streams: []string{streamAAC96}, ID: morningLight, Artwork: true,
		},
		{
			Title: "Only AAC", User: "duskline", Access: accessPlayable, Streams: []string{streamAAC}, ID: OnlyAAC,
			Artwork: false,
		},
		{
			Title: "Low AAC", User: "duskline", Access: accessPlayable, Streams: []string{streamAAC96}, ID: LowAAC,
			Artwork: true,
		},
		{
			Title: "Teaser", User: "label", Access: accessPreview, Streams: []string{streamPreview}, ID: Teaser,
			Artwork: true,
		},
		{Title: "Locked Away", User: "label", Access: accessBlocked, Streams: nil, ID: LockedAway, Artwork: true},
		{
			Title: "Sealed", User: "label", Access: accessPlayable, Streams: []string{streamDRM}, ID: Sealed,
			Artwork: true,
		},
		{
			Title: "Older Mix", User: "nick", Access: accessPlayable, Streams: []string{streamAAC}, ID: OlderMix,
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
			Title: "Road Trip", Tracks: []int{NightDrive, morningLight, OnlyAAC}, ID: RoadTrip,
			Created: day(time.January, 1), Modified: day(time.March, 1),
		},
		{
			Title: "Late Night", Tracks: []int{LowAAC, Sealed}, ID: LateNight, Created: day(time.February, 1),
			Modified: day(time.February, 2),
		},
		{Title: "Empty", Tracks: nil, ID: blank, Created: day(time.January, 15), Modified: day(time.January, 15)},
	}
}

// likes returns the IDs of the account's liked tracks, newest first.
//
// Returns:
//   - []int: the IDs.
func likes() []int {
	return []int{NightDrive, morningLight, Teaser, LockedAway}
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
