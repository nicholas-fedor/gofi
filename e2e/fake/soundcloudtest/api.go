// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloudtest

import (
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// What the catalog's entries say.
const (
	// trackDuration is how long every track of the catalog lasts, in milliseconds, as its audio
	// does.
	trackDuration = 4000
	// releaseYear is every track's year of release.
	releaseYear = 2026
	// keyURN names an entry's URN, in the API's answers and in its paths.
	keyURN = "urn"
	// defaultLimit is how many entries a page has when the request sets no limit.
	defaultLimit = 50
	// apiTime is the format of the API's dates, such as 2017/04/10 14:48:03 +0000.
	apiTime = "2006/01/02 15:04:05 -0700"
)

// Calls returns the API's requests so far, as method and path, such as "GET /me/likes/tracks".
//
// Returns:
//   - []string: the requests, in order.
func (f *Fake) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.calls...)
}

// apiHandler routes the sign-in and the API.
//
// Returns:
//   - [http.Handler]: the handler.
func (f *Fake) apiHandler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /authorize", f.authorize)
	mux.HandleFunc("POST /oauth/token", f.token)
	mux.HandleFunc("GET /me", f.guarded(f.me))
	mux.HandleFunc("GET /me/likes/tracks", f.guarded(f.trackPage(likes)))
	mux.HandleFunc("GET /me/reposts/tracks", f.guarded(f.trackPage(reposts)))
	mux.HandleFunc("GET /me/playlists", f.guarded(f.playlistPage(ownPlaylists)))
	mux.HandleFunc("GET /playlists", f.guarded(f.playlistPage(searchPlaylists)))
	mux.HandleFunc("GET /playlists/{urn}", f.guarded(f.playlist))
	mux.HandleFunc("GET /playlists/{urn}/tracks", f.guarded(f.playlistTracks))
	mux.HandleFunc("GET /tracks", f.guarded(f.searchTracks))
	mux.HandleFunc("GET /tracks/{urn}", f.guarded(f.track))
	mux.HandleFunc("GET /tracks/{urn}/streams", f.guarded(f.streams))
	mux.HandleFunc("GET /tracks/{urn}/streams/{kind}/{transport}", f.guarded(f.streamLink))

	return mux
}

// guarded wraps an API handler with the access token check.
//
// Parameters:
//   - next: the handler.
//
// Returns:
//   - [http.HandlerFunc]: the wrapped handler.
func (f *Fake) guarded(next http.HandlerFunc) http.HandlerFunc {
	return func(resp http.ResponseWriter, req *http.Request) {
		if status := f.authorized(req); status != 0 {
			apiError(resp, status)

			return
		}

		next(resp, req)
	}
}

// me answers "/me" with the account.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) me(resp http.ResponseWriter, _ *http.Request) {
	user := f.user()

	reply(resp, http.StatusOK, map[string]any{
		keyURN: "soundcloud:users:1", "username": user, "permalink_url": "https://soundcloud.com/" + user,
		"likes_count": len(likes()), "public_favorites_count": len(likes()), "reposts_count": len(reposts()),
		"playlist_count": len(playlists()), "avatar_url": f.cdnURL() + "/avatars-1-large.jpg",
	})
}

// trackPage answers a listing of tracks with cursor paging.
//
// Parameters:
//   - ids: the listing's track IDs.
//
// Returns:
//   - [http.HandlerFunc]: the handler.
func (f *Fake) trackPage(ids func() []int) http.HandlerFunc {
	return func(resp http.ResponseWriter, req *http.Request) {
		f.page(resp, req, f.tracksOf(ids()))
	}
}

// playlistPage answers a listing of playlists with cursor paging.
//
// Parameters:
//   - lists: the listing's playlists for the request.
//
// Returns:
//   - [http.HandlerFunc]: the handler.
func (f *Fake) playlistPage(lists func(req *http.Request) []playlist) http.HandlerFunc {
	return func(resp http.ResponseWriter, req *http.Request) {
		found := lists(req)
		items := make([]any, 0, len(found))

		for _, list := range found {
			items = append(items, f.playlistJSON(list))
		}

		f.page(resp, req, items)
	}
}

// playlist answers one playlist without its tracks.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) playlist(resp http.ResponseWriter, req *http.Request) {
	list, ok := playlistByURN(req.PathValue(keyURN))
	if !ok {
		apiError(resp, http.StatusNotFound)

		return
	}

	reply(resp, http.StatusOK, f.playlistJSON(list))
}

// playlistTracks answers a playlist's tracks with cursor paging.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) playlistTracks(resp http.ResponseWriter, req *http.Request) {
	list, ok := playlistByURN(req.PathValue(keyURN))
	if !ok {
		apiError(resp, http.StatusNotFound)

		return
	}

	f.page(resp, req, f.tracksOf(list.Tracks))
}

// searchTracks answers a track search with the tracks whose title or uploader holds the query.
// It answers only the tracks the access filter lets through. Like SoundCloud's default, the
// filter leaves blocked tracks out unless it names them.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) searchTracks(resp http.ResponseWriter, req *http.Request) {
	query := req.URL.Query().Get("q")
	access := req.URL.Query().Get("access")

	if access == "" {
		access = accessPlayable + "," + accessPreview
	}

	var ids []int

	allowed := strings.Split(access, ",")

	for _, track := range Catalog() {
		found := matches(track.Title, query) || matches(track.User, query)
		if found && slices.Contains(allowed, track.Access) {
			ids = append(ids, track.ID)
		}
	}

	f.page(resp, req, f.tracksOf(ids))
}

// track answers one track.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) track(resp http.ResponseWriter, req *http.Request) {
	track, ok := trackByURN(req.PathValue(keyURN))
	if !ok {
		apiError(resp, http.StatusNotFound)

		return
	}

	reply(resp, http.StatusOK, f.trackJSON(track))
}

// page answers one page of a listing with the entries after the cursor. The page has as many
// entries as the request's limit allows, or as [Options.PageSize] allows when that is smaller. It
// gives the address of the next page while one follows.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
//   - items: the whole listing.
func (f *Fake) page(resp http.ResponseWriter, req *http.Request, items []any) {
	query := req.URL.Query()

	from, err := strconv.Atoi(query.Get("cursor"))
	if err != nil {
		from = 0
	}

	limit, err := strconv.Atoi(query.Get("limit"))
	if err != nil || limit <= 0 {
		limit = defaultLimit
	}

	if size := f.pageSize(); size > 0 && size < limit {
		limit = size
	}

	from = min(max(from, 0), len(items))

	to := min(from+limit, len(items))

	body := map[string]any{"collection": items[from:to]}

	if to < len(items) {
		next := url.Values{}

		maps.Copy(next, query)

		next.Set("cursor", strconv.Itoa(to))

		body["next_href"] = f.apiURL() + req.URL.Path + "?" + next.Encode()
	}

	reply(resp, http.StatusOK, body)
}

// tracksOf returns the catalog's tracks as the API writes them.
//
// Parameters:
//   - ids: the track IDs.
//
// Returns:
//   - []any: the tracks, in order.
func (f *Fake) tracksOf(ids []int) []any {
	items := make([]any, 0, len(ids))

	for _, id := range ids {
		if track, ok := trackByURN(TrackURN(id)); ok {
			items = append(items, f.trackJSON(track))
		}
	}

	return items
}

// trackJSON writes a track as the API does.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - map[string]any: the track.
func (f *Fake) trackJSON(track Track) map[string]any {
	id := strconv.Itoa(track.ID)

	artwork := any(nil)
	if track.Artwork {
		artwork = f.cdnURL() + "/artworks-" + id + "-large.jpg"
	}

	return map[string]any{
		"kind": "track", keyURN: TrackURN(track.ID), "title": track.Title, "duration": trackDuration,
		"access": track.Access, "genre": "Electronic", "release_year": releaseYear, "artwork_url": artwork,
		"streamable": track.Access != accessBlocked, "permalink_url": "https://soundcloud.com/" + track.User + "/" + id,
		"user": map[string]any{
			keyURN: "soundcloud:users:" + id, "username": track.User,
			"avatar_url": f.cdnURL() + "/avatars-" + id + "-large.jpg",
		},
	}
}

// playlistJSON writes a playlist as the API does, without its tracks.
//
// Parameters:
//   - list: the playlist.
//
// Returns:
//   - map[string]any: the playlist.
func (f *Fake) playlistJSON(list playlist) map[string]any {
	return map[string]any{
		"created_at": list.Created.Format(apiTime), "last_modified": list.Modified.Format(apiTime),
		"kind": "playlist", keyURN: PlaylistURN(list.ID), "title": list.Title, "track_count": len(list.Tracks),
		"duration": trackDuration * len(list.Tracks), "artwork_url": f.cdnURL() + "/artworks-p" +
			strconv.Itoa(list.ID) + "-large.jpg",
		"user": map[string]any{keyURN: "soundcloud:users:1", "username": f.user()},
	}
}

// pageSize returns the page size the options set.
//
// Returns:
//   - int: the size, or 0 for the request's limit.
func (f *Fake) pageSize() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.opts.PageSize
}

// user returns the account's username.
//
// Returns:
//   - string: the username.
func (f *Fake) user() string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.opts.User
}

// ownPlaylists returns the account's playlists, whatever the request.
//
// Returns:
//   - []playlist: the playlists.
func ownPlaylists(*http.Request) []playlist {
	return playlists()
}

// searchPlaylists returns the playlists whose title holds a playlist search's query.
//
// Parameters:
//   - req: the search.
//
// Returns:
//   - []playlist: the playlists that match.
func searchPlaylists(req *http.Request) []playlist {
	query := req.URL.Query().Get("q")

	return slices.DeleteFunc(playlists(), func(list playlist) bool { return !matches(list.Title, query) })
}
