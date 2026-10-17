// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

// user is a SoundCloud user as the API writes it.
//
//nolint:tagliatelle // The fields match SoundCloud's API.
type user struct {
	// URN is the user's URN.
	URN string `json:"urn"`
	// Username is the user's name.
	Username string `json:"username"`
	// AvatarURL is the user's picture, at the API's default size.
	AvatarURL string `json:"avatar_url"`
}

// account is the signed-in user, from /me.
//
//nolint:tagliatelle // The fields match SoundCloud's API.
type account struct {
	// Username is the user's name.
	Username string `json:"username"`
	// LikesCount is how many tracks the user likes.
	LikesCount int `json:"likes_count"`
	// PublicFavoritesCount is how many tracks the user likes publicly, which older accounts give
	// in place of LikesCount.
	PublicFavoritesCount int `json:"public_favorites_count"`
	// RepostsCount is how many tracks and playlists the user reposted.
	RepostsCount int `json:"reposts_count"`
}

// track is a track as the API writes it.
//
//nolint:tagliatelle // The fields match SoundCloud's API.
type track struct {
	// User is the uploader.
	User user `json:"user"`
	// URN is the track's URN.
	URN string `json:"urn"`
	// Title is the track's title.
	Title string `json:"title"`
	// ArtworkURL is the track's artwork at the API's default size, or "".
	ArtworkURL string `json:"artwork_url"`
	// Access is the account's access to the track: playable, preview or blocked.
	Access string `json:"access"`
	// Genre is the track's genre.
	Genre string `json:"genre"`
	// Duration is the track's length in milliseconds.
	Duration int64 `json:"duration"`
	// ReleaseYear is the year of release, or 0.
	ReleaseYear int `json:"release_year"`
}

// playlist is a playlist as the API writes it.
//
//nolint:tagliatelle // The fields match SoundCloud's API.
type playlist struct {
	// User is the playlist's owner.
	User user `json:"user"`
	// URN is the playlist's URN.
	URN string `json:"urn"`
	// Title is the playlist's title.
	Title string `json:"title"`
	// ArtworkURL is the playlist's artwork at the API's default size, or "".
	ArtworkURL string `json:"artwork_url"`
	// TrackCount is how many tracks it holds.
	TrackCount int `json:"track_count"`
	// Duration is its length in milliseconds.
	Duration int64 `json:"duration"`
}

// page is one page of a listing read with linked_partitioning.
//
//nolint:tagliatelle // The fields match SoundCloud's API.
type page[T any] struct {
	// NextHref is the address of the next page, or "" on the last.
	NextHref string `json:"next_href"`
	// Collection holds the page's entries.
	Collection []T `json:"collection"`
}

// streamLinks are the links of a track's transcodings, from /tracks/{urn}/streams. A
// transcoding SoundCloud does not have is left out.
//
//nolint:tagliatelle // The fields match SoundCloud's API.
type streamLinks struct {
	// Progressive is a progressive MP3 at 128 kbit/s, which SoundCloud stopped giving in 2026.
	Progressive string `json:"http_mp3_128_url"`
	// MP3 is MP3 at 128 kbit/s over HLS.
	MP3 string `json:"hls_mp3_128_url"`
	// AAC is AAC at 160 kbit/s over HLS, in fragmented MP4.
	AAC string `json:"hls_aac_160_url"`
	// AAC96 is AAC at 96 kbit/s over HLS, for tracks whose upload has less than 160 kbit/s.
	AAC96 string `json:"hls_aac_96_url"`
	// Preview is a 30-second MP3 preview.
	Preview string `json:"preview_mp3_128_url"`
}
