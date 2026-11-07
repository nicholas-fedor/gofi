// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// Artist is an artist a source lists.
type Artist struct {
	// Source is the key of the source that lists the artist, such as "local" or "subsonic:3".
	Source string
	// Ref identifies the artist within its source, for [AlbumQuery.Artist]. It is opaque and
	// never carries credentials.
	Ref string
	// Name is the display name.
	Name string
	// Albums is how many albums the source holds by the artist, or 0 when unknown.
	Albums int
}

// Album is an album a source lists.
type Album struct {
	// Added is when the source added the album, or the zero time when unknown.
	Added time.Time
	// Source is the key of the source that lists the album, such as "local" or "subsonic:3".
	Source string
	// Ref identifies the album within its source, for listing its tracks. It is opaque and
	// never carries credentials.
	Ref string
	// Title is the album name.
	Title string
	// Artist is the album artist, or "" when unknown.
	Artist string
	// Genre is the album's genre, or "" when unknown.
	Genre string
	// Year is the release year, or 0 when unknown.
	Year int
	// Tracks is how many tracks the album holds, or 0 when unknown.
	Tracks int
	// Duration is the total length of the album's tracks, or 0 when unknown.
	Duration time.Duration
}

// Track is a playable track a source lists.
type Track struct {
	// Source is the key the track's source is registered under, such as "local"
	// or "subsonic:3".
	Source string
	// Ref identifies the track within its source, for [Source.Open]. It is opaque and never
	// carries credentials.
	Ref string
	// Title is the track name.
	Title string
	// Artist is the track artist, or "" when unknown.
	Artist string
	// Album is the album name, or "" when unknown.
	Album string
	// AlbumRef is the [Album.Ref] of the track's album in its source, or "" when unknown. The
	// track's cover art is fetched by it. It is opaque and never carries credentials.
	AlbumRef string
	// Genre is the track's genre, or "" when unknown.
	Genre string
	// Format is how the track's file is encoded, with unknown fields at their zero values.
	Format audio.Format
	// Gain is the track's ReplayGain data as its tags or its server give it. The values they do
	// not give are flagged.
	Gain audio.Gain
	// Year is the release year, or 0 when unknown.
	Year int
	// Disc is the disc number, or 0 when unknown.
	Disc int
	// Number is the track number on its disc, or 0 when unknown.
	Number int
	// Duration is the track length, or 0 when unknown.
	Duration time.Duration
}

// Results are the matches a search finds in one source, by kind.
type Results struct {
	// Artists are the artists that match.
	Artists []Artist
	// Albums are the albums that match.
	Albums []Album
	// Tracks are the playable tracks that match, with the ones their source cannot play in full
	// beside them.
	Tracks []Track
	// Playlists are the playlists that match, from a source that has playlists, such as
	// YouTube. Sources organized around albums leave it empty.
	Playlists []Playlist
}
