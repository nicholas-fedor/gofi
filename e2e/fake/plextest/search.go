// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

// hubs is the wrapper around a search response.
type hubs struct {
	// MediaContainer holds the response.
	MediaContainer hubsBody `json:"MediaContainer"` //nolint:tagliatelle // The Plex wire format capitalizes it.
}

// hubsBody is the body of a search response.
type hubsBody struct {
	// Hub lists the groups of results.
	Hub []hub `json:"Hub"` //nolint:tagliatelle // The Plex wire format capitalizes it.
	// Size is the number of groups.
	Size int `json:"size"`
}

// hub is one group of search results, which share one type.
type hub struct {
	// HubIdentifier names the group.
	HubIdentifier string `json:"hubIdentifier"`
	// Title is the group's heading.
	Title string `json:"title"`
	// Type is the type of every result.
	Type string `json:"type"`
	// Directory lists artists and albums, which the fake sends as directories as servers may.
	Directory []item `json:"Directory,omitempty"` //nolint:tagliatelle // The Plex wire format capitalizes it.
	// Metadata lists the other results.
	Metadata []item `json:"Metadata,omitempty"` //nolint:tagliatelle // The Plex wire format capitalizes it.
	// Size is the number of results.
	Size int `json:"size"`
}

// playlistKey is the rating key of the playlist every search finds.
const playlistKey = "900"

// serveSearch answers a search: up to limit artists, albums and tracks whose titles contain the
// query in any case, then a group of playlists that gofi does not show. Tracks come without
// their files, so callers fetch those by rating key. With no music to search it answers 404, as
// a server with no libraries does.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (l *library) serveSearch(resp http.ResponseWriter, req *http.Request) {
	query := strings.ToLower(req.URL.Query().Get("query"))

	limit, err := strconv.Atoi(req.URL.Query().Get("limit"))
	if query == "" || err != nil || limit < 1 {
		http.Error(resp, "bad search", http.StatusBadRequest)

		return
	}

	if len(l.all) == 0 {
		http.NotFound(resp, req)

		return
	}

	artists, albums, tracks := l.matches("artist", query, limit), l.matches("album", query, limit),
		l.matches("track", query, limit)
	playlists := []item{{
		RatingKey: playlistKey, Type: "playlist", Title: "Mix", ParentRatingKey: "", ParentTitle: "",
		GrandparentTitle: "", GrandparentRatingKey: "", Media: nil,
		Genre: nil, LeafCount: 0, Index: 0, ParentIndex: 0, Year: 0, ParentYear: 0, Duration: 0, AddedAt: 0,
		ViewCount: 0, LastViewedAt: 0,
	}}

	groups := []hub{
		group("artist", "Artists", artists, nil),
		group("album", "Albums", albums, nil),
		group("track", "Tracks", nil, tracks),
		group("playlist", "Playlists", nil, playlists),
	}

	// Results of strings and numbers always encode.
	raw, _ := json.Marshal(hubs{MediaContainer: hubsBody{Hub: groups, Size: len(groups)}})

	reply(resp, string(raw))
}

// group returns a group of search results, named for their type.
//
// Parameters:
//   - kind: the type of every result.
//   - title: the group's heading.
//   - directory: the results sent as directories.
//   - metadata: the other results.
//
// Returns:
//   - hub: the group.
func group(kind, title string, directory, metadata []item) hub {
	return hub{
		HubIdentifier: kind, Title: title, Type: kind, Directory: directory, Metadata: metadata,
		Size: len(directory) + len(metadata),
	}
}

// matches returns up to limit items of one type whose titles contain query, without their
// files.
//
// Parameters:
//   - kind: the type.
//   - query: the text to find, in lower case.
//   - limit: the most items to return.
//
// Returns:
//   - []item: the matching items.
func (l *library) matches(kind, query string, limit int) []item {
	found := make([]item, 0, min(limit, len(l.all)))

	for _, candidate := range l.all {
		if len(found) == limit {
			break
		}

		if candidate.item.Type == kind && strings.Contains(strings.ToLower(candidate.item.Title), query) {
			match := candidate.item

			match.Media = nil
			found = append(found, match)
		}
	}

	return found
}
