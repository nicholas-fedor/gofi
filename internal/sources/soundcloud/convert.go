// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"fmt"
	"regexp"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// The access levels SoundCloud gives a track.
const (
	// accessPreview is a track the account may preview alone.
	accessPreview = "preview"
	// accessBlocked is a track the account may not stream.
	accessBlocked = "blocked"
	// artSize is the artwork size gofi asks for: 500 pixels a side, the largest square
	// SoundCloud's artwork addresses name below the original, and close to [sources.ArtSize].
	artSize = "t500x500"
)

var (
	// trackURN is the form of a track's URN.
	trackURN = regexp.MustCompile(`^soundcloud:tracks:\d+$`)
	// playlistURN is the form of a playlist's URN.
	playlistURN = regexp.MustCompile(`^soundcloud:playlists:\d+$`)
	// artSuffix is the size an artwork address names, such as -large or -t300x300, before its
	// extension.
	artSuffix = regexp.MustCompile(`-(large|crop|badge|small|tiny|mini|original|t[0-9]+x[0-9]+)\.(jpg|jpeg|png)$`)
)

// trackOf turns a track the API wrote into the source's, with the uploader as its artist, and
// remembers its artwork, length and access.
//
// Parameters:
//   - item: the track.
//
// Returns:
//   - sources.Track: the track, whose ref and album ref are its URN.
func (s *Source) trackOf(item *track) sources.Track {
	length := time.Duration(item.Duration) * time.Millisecond

	artwork := item.ArtworkURL
	if artwork == "" {
		artwork = item.User.AvatarURL
	}

	s.known.keep(item.URN, note{artwork: artwork, duration: length, access: availabilityOf(item.Access)})

	return sources.Track{
		Source: s.key, Ref: item.URN, Title: item.Title, Artist: item.User.Username, Album: "", AlbumRef: item.URN,
		Genre: item.Genre, Format: playback.Format{}, Gain: playback.Gain{}, Year: item.ReleaseYear, Disc: 0,
		Number: 0, Duration: length,
	}
}

// tracksOf turns the tracks the API wrote into the source's.
//
// Parameters:
//   - items: the tracks.
//
// Returns:
//   - []sources.Track: the tracks, in order, without those that have no URN.
func (s *Source) tracksOf(items []track) []sources.Track {
	tracks := make([]sources.Track, 0, len(items))

	for i := range items {
		if trackURN.MatchString(items[i].URN) {
			tracks = append(tracks, s.trackOf(&items[i]))
		}
	}

	return tracks
}

// playlistOf turns a playlist the API wrote into the source's, and remembers its artwork.
//
// Parameters:
//   - item: the playlist.
//
// Returns:
//   - sources.Playlist: the playlist, whose ref is its URN.
func (s *Source) playlistOf(item *playlist) sources.Playlist {
	s.known.keep(item.URN, note{artwork: item.ArtworkURL, duration: 0, access: sources.Available})

	return sources.Playlist{
		Source: s.key, Ref: item.URN, Title: item.Title, Owner: item.User.Username, Count: item.TrackCount,
		Duration: time.Duration(item.Duration) * time.Millisecond,
	}
}

// availabilityOf reads a track's access level.
//
// Parameters:
//   - access: the level the API gives, such as playable.
//
// Returns:
//   - sources.Availability: [sources.PreviewOnly], [sources.Unavailable], or
//     [sources.Available] for playable or a level SoundCloud does not name.
func availabilityOf(access string) sources.Availability {
	switch access {
	case accessPreview:
		return sources.PreviewOnly
	case accessBlocked:
		return sources.Unavailable
	default:
		return sources.Available
	}
}

// artURL returns an artwork address at the size gofi shows.
//
// Parameters:
//   - raw: the address the API gave, at its default size, such as ...-large.jpg.
//
// Returns:
//   - string: the address naming the t500x500 size, or raw when it names no size gofi knows.
func artURL(raw string) string {
	return artSuffix.ReplaceAllString(raw, "-"+artSize+".$2")
}

// checkTrack refuses a ref that is not a track's URN, before it reaches a request's path.
//
// Parameters:
//   - ref: the ref.
//
// Returns:
//   - error: [ErrBadRef], or nil.
func checkTrack(ref string) error {
	if !trackURN.MatchString(ref) {
		return fmt.Errorf("%w: %q", ErrBadRef, ref)
	}

	return nil
}
