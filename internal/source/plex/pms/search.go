// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Hub is one group of search results of one type.
type Hub struct {
	// Type is the type of every result, which is [ItemArtist], [ItemAlbum], or [ItemTrack].
	Type string
	// Metadata lists the results, best first.
	Metadata []Metadata
}

// searchResult is the wrapper around a search response.
type searchResult struct {
	// MediaContainer holds the response.
	MediaContainer searchBody `json:"MediaContainer"` //nolint:tagliatelle // The Plex wire format capitalizes it.
}

// searchBody is the body of a search response.
type searchBody struct {
	// Hub lists the groups of results, one for each type.
	Hub []searchHub `json:"Hub"` //nolint:tagliatelle // The Plex wire format capitalizes it.
}

// searchHub is one group of search results as the server sends it. Artists and albums may be
// listed as directories.
type searchHub struct {
	// Type is the type of every result in the group.
	Type string `json:"type"`
	// Metadata lists results.
	Metadata []Metadata `json:"Metadata"` //nolint:tagliatelle // The Plex wire format capitalizes it.
	// Directory lists results sent as directories.
	Directory []Metadata `json:"Directory"` //nolint:tagliatelle // The Plex wire format capitalizes it.
}

// Metadata looks items up by their rating keys in one request, such as tracks a search returned
// without their files. Items the server does not have are left out. The rest come in the server's
// order, and the caller matches them up by rating key.
//
// Parameters:
//   - ctx: bounds the call.
//   - ratingKeys: the items' rating keys.
//
// Returns:
//   - []Metadata: the items the server has.
//   - error: an error before any request for a key that is not all digits, or the call failure.
func (s *MediaServer) Metadata(ctx context.Context, ratingKeys []string) ([]Metadata, error) {
	if len(ratingKeys) == 0 {
		return nil, nil
	}

	for _, key := range ratingKeys {
		err := checkKey(key)
		if err != nil {
			return nil, err
		}
	}

	var result listResponse

	//nolint:gosec // The keys are checked as digits, and the server reads them comma-separated in one segment.
	target := s.base.JoinPath("library", "metadata", strings.Join(ratingKeys, ","))

	err := GetJSON(ctx, s.http, s.id, http.MethodGet, target, s.token, &result)

	switch {
	case errors.Is(err, ErrNotFound):
		// The server answers 404 when it has none of the items.
		return nil, nil
	case err != nil:
		return nil, err
	default:
		return result.MediaContainer.items(), nil
	}
}

// Search asks the server for the artists, albums, and tracks of one music library that match query.
// The request includes the library's key, since a server may leave its music out of a search across
// its libraries.
//
// Parameters:
//   - ctx: bounds the call.
//   - section: the music library's key.
//   - query: what to look for, or a blank query to send no request.
//   - limit: the most results of each type, at least 1.
//
// Returns:
//   - []Hub: the groups of artists, albums, and tracks that have results, in the server's order,
//     where tracks may come without their files, which [MediaServer.Metadata] fills in.
//   - error: an error before any request for a limit below 1 or a library key that is not all
//     digits, or the call failure.
func (s *MediaServer) Search(ctx context.Context, section, query string, limit int) ([]Hub, error) {
	if limit < 1 {
		return nil, fmt.Errorf("%d results of each type: %w", limit, errBadPage)
	}

	err := checkKey(section)
	if err != nil {
		return nil, err
	}

	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}

	target := s.base.JoinPath("hubs", "search")

	target.RawQuery = url.Values{
		"query": {query}, "limit": {strconv.Itoa(limit)}, "sectionId": {section},
	}.Encode()

	var result searchResult

	err = GetJSON(ctx, s.http, s.id, http.MethodGet, target, s.token, &result)

	switch {
	case errors.Is(err, ErrNotFound):
		// The server answers 404 when it has nothing to search, such as no libraries.
		return nil, nil
	case err != nil:
		return nil, err
	default:
		return musicHubs(result.MediaContainer.Hub, limit), nil
	}
}

// musicHubs keeps the groups of artists, albums, and tracks that have results, each cut to limit in
// case the server sent more.
//
// Parameters:
//   - hubs: the groups as the server sent them.
//   - limit: the most results of each group.
//
// Returns:
//   - []Hub: the groups kept.
func musicHubs(hubs []searchHub, limit int) []Hub {
	kept := make([]Hub, 0, len(hubs))

	for i := range hubs {
		results := withKeys(hubs[i].Metadata, hubs[i].Directory)

		if isMusic(hubs[i].Type) && len(results) > 0 {
			kept = append(kept, Hub{Type: hubs[i].Type, Metadata: results[:min(len(results), limit)]})
		}
	}

	return kept
}

// isMusic reports whether the results of a search group are artists, albums, or tracks.
//
// Parameters:
//   - kind: the group's type.
//
// Returns:
//   - bool: whether gofi shows the group.
func isMusic(kind string) bool {
	switch kind {
	case ItemArtist, ItemAlbum, ItemTrack:
		return true
	default:
		return false
	}
}
