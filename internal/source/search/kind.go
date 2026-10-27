// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Kind narrows a search to one kind of match.
type Kind int

// KindSearcher is a [Searcher] that can be asked for one kind of match alone, such as a source
// whose API counts each kind apart, so a narrowed search asks it for nothing it drops.
type KindSearcher interface {
	source.Searcher

	// SearchKind returns up to limit matches of kind for query, as Search does for every kind,
	// with the other kinds empty. kind is never [KindAll].
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - query: the words to match, as the user typed them.
	//   - kind: the kind of match to return.
	//   - limit: the most matches to return.
	//
	// Returns:
	//   - media.Results: the matches of kind.
	//   - error: the failure to search.
	SearchKind(ctx context.Context, query string, kind Kind, limit int) (media.Results, error)
}

// narrowed is a [source.Searcher] that answers with one kind of match of another searcher.
type narrowed struct {
	// src is the searcher asked.
	src source.Searcher
	// kind is the kind of match kept.
	kind Kind
}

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
	// KindPlaylists asks for playlists alone, which a source with playlists, such as YouTube,
	// finds.
	KindPlaylists
)

// A narrowed searcher answers searches as its source does.
var _ source.Searcher = narrowed{src: nil, kind: KindAll}

// Keep returns the matches of the kind in results, with the other kinds empty. [KindAll] keeps
// every match.
//
// Parameters:
//   - results: the matches of every kind.
//
// Returns:
//   - media.Results: the matches kept. Their slices are results' own.
func (k Kind) Keep(results media.Results) media.Results {
	switch k {
	case KindArtists:
		return media.Results{Artists: results.Artists, Albums: nil, Tracks: nil, Playlists: nil}
	case KindAlbums:
		return media.Results{Artists: nil, Albums: results.Albums, Tracks: nil, Playlists: nil}
	case KindTracks:
		return media.Results{Artists: nil, Albums: nil, Tracks: results.Tracks, Playlists: nil}
	case KindPlaylists:
		return media.Results{Artists: nil, Albums: nil, Tracks: nil, Playlists: results.Playlists}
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

// Narrow returns a searcher that answers src's searches with the matches of kind alone, to pass
// to [Ask]. It asks a [KindSearcher] for that kind only, and drops the other kinds from the
// answer of any other searcher.
//
// Parameters:
//   - src: the source to ask.
//   - kind: the kind of match to keep.
//
// Returns:
//   - source.Searcher: src itself for [KindAll], or the narrowed searcher.
//
//nolint:ireturn // The narrowed searcher stands in for src.
func Narrow(src source.Searcher, kind Kind) source.Searcher {
	if kind == KindAll {
		return src
	}

	return narrowed{src: src, kind: kind}
}

// Search asks the source for the matches of the narrowed kind.
//
// Parameters:
//   - ctx: bounds the requests.
//   - query: the words to match.
//   - limit: the most matches to return.
//
// Returns:
//   - media.Results: the matches of the kind, with the other kinds empty.
//   - error: the source's failure to search.
func (n narrowed) Search(ctx context.Context, query string, limit int) (media.Results, error) {
	var (
		found media.Results
		err   error
	)

	if one, ok := n.src.(KindSearcher); ok {
		found, err = one.SearchKind(ctx, query, n.kind, limit)
	} else {
		found, err = n.src.Search(ctx, query, limit)
	}

	if err != nil {
		return media.Results{}, err //nolint:wrapcheck // The answer carries the source's own error.
	}

	return n.kind.Keep(found), nil
}
