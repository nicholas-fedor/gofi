// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

// Kind narrows a search to one kind of match.
type Kind int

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
