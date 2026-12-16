// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"slices"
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
	// SortTitle is the name the source sorts the album under, or "" when it gives none.
	SortTitle string
	// Artist is the album artist, or "" when unknown.
	Artist string
	// ArtistRef is the [Artist.Ref] of the album artist in its source, as the source lists its
	// artists, or "" when unknown or when the source lists none. It is opaque and never carries
	// credentials.
	ArtistRef string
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
	// Ref identifies the track within its source, for the source that opens it. It is opaque and never
	// carries credentials.
	Ref string
	// Title is the track name.
	Title string
	// Artist is the track artist, or "" when unknown.
	Artist string
	// ArtistRef is the [Artist.Ref] of the track's album artist in its source, as the source lists
	// its artists, or "" when unknown or when the source lists none. It is opaque and never carries
	// credentials.
	ArtistRef string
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

// Availability says how much of a listed track its source lets gofi play.
type Availability int

// Kind narrows a search to one kind of match.
type Kind int

// Playlist is a playlist a source lists, such as a YouTube playlist or mix.
type Playlist struct {
	// Source is the key of the source that lists the playlist, such as "youtube:4".
	Source string
	// Ref identifies the playlist within its source, for listing its tracks and fetching its
	// cover. It is opaque and never carries credentials.
	Ref string
	// Title is the playlist name.
	Title string
	// Owner is who made the playlist, such as a channel, or "" when unknown.
	Owner string
	// Count is how many tracks the playlist holds, or 0 when unknown.
	Count int
	// Duration is the total length of the playlist's tracks, or 0 when unknown.
	Duration time.Duration
	// Smart reports whether the source fills the playlist by rules of its own, as a server's
	// smart playlist. Its entries change without an edit.
	Smart bool
	// ReadOnly reports whether the source refuses the user's changes to the playlist, as a server
	// does for a playlist another user owns.
	ReadOnly bool
}

// Availabilities. The zero value is [Available].
const (
	// Available is a track the source plays in full.
	Available Availability = iota
	// PreviewOnly is a track the source serves only as a short preview, which gofi does not play.
	PreviewOnly
	// Unavailable is a track whose metadata the source shows but which it does not stream.
	Unavailable
)

// Kinds of match. KindAll is the zero Kind.
const (
	// KindAll asks for every kind of match.
	KindAll Kind = iota
	// KindArtists asks for artists alone.
	KindArtists
	// KindAlbums asks for albums alone.
	KindAlbums
	// KindTracks asks for tracks alone.
	KindTracks
	// KindPlaylists asks for playlists alone. A source with playlists finds them, such as
	// YouTube.
	KindPlaylists
)

// String says what the TUI shows beside a track the source cannot play.
//
// Returns:
//   - string: "", "preview only" or "unavailable".
func (a Availability) String() string {
	switch a {
	case PreviewOnly:
		return "preview only"
	case Unavailable:
		return "unavailable"
	case Available:
		return ""
	default:
		return ""
	}
}

// Keep returns the matches of the kind in results, with the other kinds empty. [KindAll] keeps
// every match.
//
// Parameters:
//   - results: the matches of every kind.
//
// Returns:
//   - Results: the matches kept. Their slices are results' own.
func (k Kind) Keep(results Results) Results {
	switch k {
	case KindArtists:
		return Results{Artists: results.Artists, Albums: nil, Tracks: nil, Playlists: nil}
	case KindAlbums:
		return Results{Artists: nil, Albums: results.Albums, Tracks: nil, Playlists: nil}
	case KindTracks:
		return Results{Artists: nil, Albums: nil, Tracks: results.Tracks, Playlists: nil}
	case KindPlaylists:
		return Results{Artists: nil, Albums: nil, Tracks: nil, Playlists: results.Playlists}
	case KindAll:
		return results
	default:
		return results
	}
}

// String names the kind, as the TUI shows it beside a search's scope.
//
// Returns:
//   - string: artists, albums, tracks or playlists, or all for KindAll and any other value.
func (k Kind) String() string {
	switch k {
	case KindArtists:
		return "artists"
	case KindAlbums:
		return "albums"
	case KindTracks:
		return "tracks"
	case KindPlaylists:
		return "playlists"
	case KindAll:
		return "all"
	default:
		return "all"
	}
}

// Editable reports whether the playlist's source lets the user rename or delete the playlist.
//
// Returns:
//   - bool: false for a read-only playlist.
func (p *Playlist) Editable() bool {
	return !p.ReadOnly
}

// EntriesEditable reports whether the playlist's source lets the user add, remove or move its
// entries. A smart playlist's source fills it by its rules alone.
//
// Returns:
//   - bool: false for a read-only or a smart playlist.
func (p *Playlist) EntriesEditable() bool {
	return !p.ReadOnly && !p.Smart
}

// Origin returns the origin of the items the playlist queues.
//
// Returns:
//   - Origin: the key of the playlist's source and its Ref.
func (p *Playlist) Origin() Origin {
	return Origin{Source: p.Source, Ref: p.Ref}
}

// OfferedPlaylistSorts returns the playlist orders a source offers: those it declares, its
// default first, or its own order alone for a source that declares none.
//
// Parameters:
//   - declared: the orders the source declares, in menu order.
//
// Returns:
//   - []PlaylistSort: the orders, in a new slice.
func OfferedPlaylistSorts(declared []PlaylistSort) []PlaylistSort {
	if len(declared) == 0 {
		return []PlaylistSort{PlaylistSourceOrder}
	}

	return slices.Clone(declared)
}

// ReversiblePlaylistSorts returns the playlist orders a source also lists the other way: every
// order it offers but its own, as [PlaylistQuery.Reversed] describes.
//
// Parameters:
//   - offered: the orders the source offers, as [OfferedPlaylistSorts] reads them.
//
// Returns:
//   - []PlaylistSort: the orders, in a new slice.
func ReversiblePlaylistSorts(offered []PlaylistSort) []PlaylistSort {
	return slices.DeleteFunc(slices.Clone(offered), func(sort PlaylistSort) bool { return sort == PlaylistSourceOrder })
}
