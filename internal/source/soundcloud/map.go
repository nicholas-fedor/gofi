// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"fmt"
	"regexp"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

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

// account is the signed-in user, from "/me".
//
//nolint:tagliatelle // The fields match SoundCloud's API.
type account struct {
	// Username is the user's name.
	Username string `json:"username"`
	// LikesCount is how many tracks the user likes.
	LikesCount int `json:"likes_count"`
	// PublicFavoritesCount is how many tracks the user likes publicly, which older accounts give in
	// place of LikesCount.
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
	// Access is the account's access to the track, which is playable, preview, or blocked.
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
	// CreatedAt is when the playlist was created, in the API's time format, or "".
	CreatedAt string `json:"created_at"`
	// LastModified is when the playlist last changed, in the API's time format, or "".
	LastModified string `json:"last_modified"`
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

// streamLinks are the links of a track's transcodings, from /tracks/{urn}/streams. A transcoding
// SoundCloud does not have is left out.
//
//nolint:tagliatelle // The fields match SoundCloud's API.
type streamLinks struct {
	// AAC is AAC at 160 kbit/s over HLS, in fragmented MP4.
	AAC string `json:"hls_aac_160_url"`
	// AAC96 is AAC at 96 kbit/s over HLS, for tracks whose upload has less than 160 kbit/s.
	AAC96 string `json:"hls_aac_96_url"`
	// Preview is a 30-second MP3 preview.
	Preview string `json:"preview_mp3_128_url"`
}

// The access levels SoundCloud gives a track.
const (
	// accessPreview is a track the account may preview alone.
	accessPreview = "preview"
	// accessBlocked is a track the account may not stream.
	accessBlocked = "blocked"
	// artSize is the size of the artwork gofi requests, 500 pixels a side. That is the largest
	// square SoundCloud's artwork addresses offer below the original, and close to
	// [source.ArtSize].
	artSize = "t500x500"
)

// apiTime is the format of the API's dates, such as a playlist's created_at.
//
// The Playlist schema's examples at https://developers.soundcloud.com/docs/api/explorer/open-api
// write them as 2017/04/10 14:48:03 +0000.
const apiTime = "2006/01/02 15:04:05 -0700"

var (
	// trackURN is the form of a track's URN.
	trackURN = regexp.MustCompile(`^soundcloud:tracks:\d+$`)
	// playlistURN is the form of a playlist's URN.
	playlistURN = regexp.MustCompile(`^soundcloud:playlists:\d+$`)
	// artSuffix is the size an artwork address names, such as -large or -t300x300, before its
	// extension.
	artSuffix = regexp.MustCompile(`-(large|crop|badge|small|tiny|mini|original|t[0-9]+x[0-9]+)\.(jpg|jpeg|png)$`)
)

// playlistOf turns a playlist the API wrote into the source's, and remembers its artwork.
//
// Parameters:
//   - item: the playlist.
//   - asked: when the listing it came in was asked for.
//
// Returns:
//   - catalog.Playlist: the playlist, whose ref is its URN, with no length when the API writes a
//     negative one or one too long for a duration.
func (s *service) playlistOf(item *playlist, asked time.Time) catalog.Playlist {
	s.known.keep(item.URN, note{artwork: item.ArtworkURL, access: catalog.Available}, asked)

	length, ok := audio.FrameTime(item.Duration, int(time.Second/time.Millisecond))
	if !ok {
		length = 0
	}

	return catalog.Playlist{
		Source: s.key, Ref: item.URN, Title: item.Title, Owner: item.User.Username, Count: item.TrackCount,
		Duration: length,
		Smart:    false, ReadOnly: false,
	}
}

// datedPlaylistOf turns a playlist the API wrote into the source's with the dates the orders read,
// and remembers its artwork.
//
// Parameters:
//   - item: the playlist.
//   - asked: when the listing it came in was asked for.
//
// Returns:
//   - catalog.DatedPlaylist: the playlist, with when it was created and last changed.
func (s *service) datedPlaylistOf(item *playlist, asked time.Time) catalog.DatedPlaylist {
	return catalog.DatedPlaylist{
		Created: apiDate(item.CreatedAt), Changed: apiDate(item.LastModified), Playlist: s.playlistOf(item, asked),
	}
}

// trackOf turns a track the API wrote into the source's, with the uploader as its artist, and
// remembers its artwork and access.
//
// Parameters:
//   - item: the track.
//   - asked: when the listing it came in was asked for.
//
// Returns:
//   - catalog.Track: the track. Its ref and album ref are its URN with no length when the API
//     writes a negative one or one too long for a duration.
func (s *service) trackOf(item *track, asked time.Time) catalog.Track {
	length, ok := audio.FrameTime(item.Duration, int(time.Second/time.Millisecond))
	if !ok {
		length = 0
	}

	artwork := item.ArtworkURL
	if artwork == "" {
		artwork = item.User.AvatarURL
	}

	s.known.keep(item.URN, note{artwork: artwork, access: availabilityOf(item.Access)}, asked)

	return catalog.Track{
		Source: s.key, Ref: item.URN, Title: item.Title, Artist: item.User.Username, ArtistRef: "", Album: "",
		AlbumRef: item.URN,
		Genre:    item.Genre, Format: audio.Format{}, Gain: audio.Gain{}, Year: item.ReleaseYear, Disc: 0,
		Number: 0, Duration: length,
	}
}

// tracksOf turns the tracks the API wrote into the source's.
//
// Parameters:
//   - items: the tracks.
//   - asked: when the listing they came in was asked for.
//
// Returns:
//   - []catalog.Track: the tracks, in order, without those that have no URN.
func (s *service) tracksOf(items []track, asked time.Time) []catalog.Track {
	tracks := make([]catalog.Track, 0, len(items))

	for i := range items {
		if trackURN.MatchString(items[i].URN) {
			tracks = append(tracks, s.trackOf(&items[i], asked))
		}
	}

	return tracks
}

// availabilityOf reads a track's access level.
//
// Parameters:
//   - access: the level the API gives, such as playable.
//
// Returns:
//   - catalog.Availability: [catalog.PreviewOnly], [catalog.Unavailable], or
//     [catalog.Available] for playable or a level SoundCloud does not name.
func availabilityOf(access string) catalog.Availability {
	switch access {
	case accessPreview:
		return catalog.PreviewOnly
	case accessBlocked:
		return catalog.Unavailable
	default:
		return catalog.Available
	}
}

// artURL returns an artwork address at the size gofi shows.
//
// Parameters:
//   - raw: the address the API gave, at its default size, such as one ending in "-large.jpg".
//
// Returns:
//   - string: the address with the "t500x500" size, or the address unchanged when it has no size
//     gofi recognizes.
func artURL(raw string) string {
	return artSuffix.ReplaceAllString(raw, "-"+artSize+".$2")
}

// checkTrack refuses a ref that is not a track's URN, before it reaches a request's path.
//
// Parameters:
//   - ref: the ref.
//
// Returns:
//   - error: an error for a ref that is no track's URN, or nil.
func checkTrack(ref string) error {
	if !trackURN.MatchString(ref) {
		return fmt.Errorf("%w: %q", errBadRef, ref)
	}

	return nil
}

// apiDate reads a date as the API writes it, such as 2017/04/10 14:48:03 +0000.
//
// A date not in that format is read in RFC 3339, the format the API's User schema names for its
// dates.
//
// Parameters:
//   - date: the date, or "".
//
// Returns:
//   - [time.Time]: the time, or the zero time for "" or a date in neither format.
func apiDate(date string) time.Time {
	for _, layout := range []string{apiTime, time.RFC3339} {
		parsed, err := time.Parse(layout, date)
		if err == nil {
			return parsed
		}
	}

	return time.Time{}
}
