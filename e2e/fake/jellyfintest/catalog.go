// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfintest

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Catalog is what a fake Jellyfin server holds for its one user. Its albums are numbered
// from 0, the newest first. Each album artist has two albums, and each album has two tracks.
type Catalog struct {
	// Albums is how many albums the user has.
	Albums int
}

// The catalog's user and limits.
const (
	// CatalogUserID is the user's ID.
	CatalogUserID = "user-1"
	// CatalogToken is the access token the catalog's server accepts.
	CatalogToken = "tok-1"
	// CatalogPlayed is when the user last played each track played at least once, in ISO 8601 with
	// the seven decimal places Jellyfin sends.
	CatalogPlayed = "2026-10-10T12:00:00.0000000Z"
	// catalogArtSize is the only cover size the catalog serves, which is the size gofi requests.
	catalogArtSize = 600
	// albumsPerArtist is how many albums each album artist has.
	albumsPerArtist = 2
	// tracksPerAlbum is how many tracks each album has.
	tracksPerAlbum = 2
	// albumIDPrefix marks an album's ID.
	albumIDPrefix = "j"
	// trackIDPrefix marks a track's ID.
	trackIDPrefix = "t"
	// artistIDPrefix marks an album artist's ID.
	artistIDPrefix = "r"
	// searchTerm is the parameter for a search's text.
	searchTerm = "searchTerm"
	// itemTypes is the parameter for the kinds of item a listing returns.
	itemTypes = "IncludeItemTypes"
	// itemsPath is the path of the item listings.
	itemsPath = "/Items"
	// typeAlbum is the kind of an album.
	typeAlbum = "MusicAlbum"
	// typeAudio is the kind of a track.
	typeAudio = "Audio"
	// sortByName is the sort by item name.
	sortByName = "SortName"
)

// Page answers one page of a listing with the listing's total. It answers 400 for a request
// without a page that counts its total or with a sort other than the listing's.
//
// Parameters:
//   - resp: the response.
//   - query: the request parameters.
//   - sortBy: the sort the listing is in, the only one it accepts.
//   - items: the whole listing, in its order.
func (c Catalog) Page(resp http.ResponseWriter, query url.Values, sortBy string, items []Item) {
	start, startErr := strconv.Atoi(query.Get("StartIndex"))
	limit, limitErr := strconv.Atoi(query.Get("Limit"))

	badPage := startErr != nil || limitErr != nil || start < 0 || limit < 1
	badQuery := query.Get("SortBy") != sortBy || query.Get("EnableTotalRecordCount") != "true"

	if badPage || badQuery {
		http.Error(resp, "bad page", http.StatusBadRequest)

		return
	}

	from := min(start, len(items))

	c.Reply(resp, query, items[from:from+min(limit, len(items)-from)], len(items))
}

// Reply writes a listing, or a server error when it cannot be encoded. Like Jellyfin, it
// leaves out the genres, added dates and streams the request's Fields do not ask for.
//
// Parameters:
//   - resp: the response.
//   - query: the request parameters.
//   - items: the listed items, which Reply changes.
//   - total: the listing's total.
func (c Catalog) Reply(resp http.ResponseWriter, query url.Values, items []Item, total int) {
	fields := strings.Split(query.Get("Fields"), ",")

	for i := range items {
		if !slices.Contains(fields, "Genres") {
			items[i].Genres = nil
		}

		if !slices.Contains(fields, "DateCreated") {
			items[i].DateCreated = ""
		}

		if !slices.Contains(fields, "MediaStreams") {
			items[i].MediaStreams = nil
		}
	}

	raw, err := json.Marshal(map[string]any{"Items": items, "TotalRecordCount": total})
	if err != nil {
		http.Error(resp, err.Error(), http.StatusInternalServerError)

		return
	}

	resp.Header().Set("Content-Type", "application/json")

	_, _ = resp.Write(raw) //nolint:errcheck // A client that hung up needs no answer.
}

// Serve answers one request the way Jellyfin would, for the token in the Authorization header
// only.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (c Catalog) Serve(resp http.ResponseWriter, req *http.Request) {
	switch {
	case !strings.Contains(req.Header.Get("Authorization"), `Token="`+CatalogToken+`"`):
		resp.WriteHeader(http.StatusUnauthorized)
	case req.URL.Path == "/System/Info":
		resp.Header().Set("Content-Type", "application/json")

		//nolint:errcheck // A client that hung up needs no answer.
		_, _ = resp.Write([]byte(`{"ServerName":"den","Version":"10.10.3"}`))
	case strings.HasSuffix(req.URL.Path, "/Images/Primary"):
		// Images are not per user. A request for one gives no user ID.
		c.primaryImage(resp, req)
	case strings.HasPrefix(req.URL.Path, "/Sessions/Playing/"):
		// A play report gives the item in its body, and the session is the token's.
		c.playReport(resp, req)
	case strings.HasPrefix(req.URL.Path, "/Audio/") && strings.HasSuffix(req.URL.Path, "/Lyrics"):
		// Lyrics are those of the token's user. A request for them gives no user ID.
		c.lyrics(resp, req)
	case req.URL.Query().Get("userId") != CatalogUserID:
		http.Error(resp, "unknown user", http.StatusBadRequest)
	default:
		c.listing(resp, req)
	}
}

// artists answers a listing of album artists: those a search finds, or a page of every artist.
// Every artist lists by name, whether by name or by when it was added is asked for.
//
// Parameters:
//   - resp: the response.
//   - query: the request parameters.
func (c Catalog) artists(resp http.ResponseWriter, query url.Values) {
	if query.Has(searchTerm) {
		c.Reply(resp, query, c.matches(query, c.artistItems()), 0)

		return
	}

	sortBy := sortByName
	if query.Get("SortBy") == "DateCreated,SortName" {
		sortBy = query.Get("SortBy")
	}

	c.Page(resp, query, sortBy, c.artistItems())
}

// items answers a listing of items of one kind: albums or tracks.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (c Catalog) items(resp http.ResponseWriter, req *http.Request) {
	query := req.URL.Query()

	switch query.Get(itemTypes) {
	case typeAlbum:
		if query.Has(searchTerm) {
			c.Reply(resp, query, c.matches(query, c.albumItems("")), 0)

			return
		}

		c.albumPage(resp, query)
	case typeAudio:
		c.tracks(resp, req)
	default:
		http.NotFound(resp, req)
	}
}

// known answers 204 for one of the numbered albums' tracks, or 404 for any other item.
//
// Parameters:
//   - resp: the response.
//   - id: the item ID.
func (c Catalog) known(resp http.ResponseWriter, id string) {
	if _, ok := c.trackAlbum(id); !ok {
		resp.WriteHeader(http.StatusNotFound)

		return
	}

	resp.WriteHeader(http.StatusNoContent)
}

// listing answers a request of the user's own: their album artists, albums and tracks, the
// report that marks a track played, and the user's data of a track.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (c Catalog) listing(resp http.ResponseWriter, req *http.Request) {
	query := req.URL.Query()

	switch {
	case req.URL.Path == "/Artists/AlbumArtists":
		c.artists(resp, query)
	case req.URL.Path == itemsPath:
		c.items(resp, req)
	case strings.HasPrefix(req.URL.Path, "/UserPlayedItems/") && query.Get("datePlayed") != "":
		c.known(resp, strings.TrimPrefix(req.URL.Path, "/UserPlayedItems/"))
	case strings.HasPrefix(req.URL.Path, "/UserItems/") && strings.HasSuffix(req.URL.Path, "/UserData"):
		c.userData(resp, strings.TrimSuffix(strings.TrimPrefix(req.URL.Path, "/UserItems/"), "/UserData"))
	default:
		http.NotFound(resp, req)
	}
}

// matches returns up to the search's limit of items whose names contain its term in any case.
//
// Parameters:
//   - query: the request parameters, with searchTerm and Limit.
//   - items: the items to search.
//
// Returns:
//   - []Item: the matches.
func (c Catalog) matches(query url.Values, items []Item) []Item {
	term := strings.ToLower(query.Get(searchTerm))
	limit, _ := strconv.Atoi(query.Get("Limit")) //nolint:errcheck // A bad limit finds nothing, as none does.

	found := make([]Item, 0, len(items))

	for i := range items {
		if len(found) < limit && strings.Contains(strings.ToLower(items[i].Name), term) {
			found = append(found, items[i])
		}
	}

	return found
}

// playReport answers a progress or stop report that gives a track and its position. Jellyfin
// needs the position for a stop to count no play. A report without a position gets 400, and one
// whose track the catalog lacks gets 404.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (c Catalog) playReport(resp http.ResponseWriter, req *http.Request) {
	var body struct {
		ItemID        string `json:"ItemId"`        //nolint:tagliatelle // The Jellyfin wire format.
		PositionTicks *int64 `json:"PositionTicks"` //nolint:tagliatelle // The Jellyfin wire format.
	}

	err := json.NewDecoder(req.Body).Decode(&body)
	if err != nil || body.PositionTicks == nil || req.Method != http.MethodPost {
		http.Error(resp, "a report names the item and its position", http.StatusBadRequest)

		return
	}

	c.known(resp, body.ItemID)
}

// primaryImage answers an album's primary image when the request limits its width to 600 pixels.
// It answers 404 for any other size and for an item the user does not have.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (c Catalog) primaryImage(resp http.ResponseWriter, req *http.Request) {
	id := strings.TrimSuffix(strings.TrimPrefix(req.URL.Path, "/Items/"), "/Images/Primary")
	number, err := strconv.Atoi(strings.TrimPrefix(id, albumIDPrefix))
	query := req.URL.Query()

	if err != nil || number < 0 || number >= c.Albums || query.Get("maxWidth") != strconv.Itoa(catalogArtSize) {
		http.NotFound(resp, req)

		return
	}

	resp.Header().Set("Content-Type", "image/jpeg")

	_, _ = resp.Write(CatalogCover(id)) //nolint:errcheck,gosec // A test server's image, for a client that may hang up.
}

// trackAlbum returns the number of a track's album.
//
// Parameters:
//   - id: the item ID.
//
// Returns:
//   - int: the album's number.
//   - bool: whether id names a track of one of the numbered albums.
func (c Catalog) trackAlbum(id string) (int, bool) {
	track, isTrack := strings.CutPrefix(id, trackIDPrefix)
	album, _, _ := strings.Cut(track, "-")
	number, err := strconv.Atoi(album)

	return number, isTrack && err == nil && number >= 0 && number < c.Albums
}

// tracks answers a listing of tracks: those a search finds, one album's, or every track. Every
// track lists in the album artist order, whichever order gofi asks for.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (c Catalog) tracks(resp http.ResponseWriter, req *http.Request) {
	query := req.URL.Query()

	switch {
	case query.Has(searchTerm):
		c.Reply(resp, query, c.matches(query, c.TrackItems(-1)), 0)
	case query.Has("ParentId"):
		number, err := strconv.Atoi(strings.TrimPrefix(query.Get("ParentId"), albumIDPrefix))
		if err != nil || number < 0 || number >= c.Albums {
			http.NotFound(resp, req)

			return
		}

		c.Reply(resp, query, c.TrackItems(number), 0)
	default:
		// The fake accepts each of the track orders gofi requests. It lists the tracks in its own
		// order for every one.
		sortBy := "AlbumArtist,Album,ParentIndexNumber,IndexNumber,SortName"
		asked := []string{
			"SortName", "Album,ParentIndexNumber,IndexNumber,SortName", "DateCreated,SortName", "Runtime,SortName",
		}

		if slices.Contains(asked, query.Get("SortBy")) {
			sortBy = query.Get("SortBy")
		}

		c.Page(resp, query, sortBy, c.TrackItems(-1))
	}
}

// userData answers the user's data of a numbered album's track, or 404 for any other item. The
// track's play count is its album's number. A track played at least once was last played at
// [CatalogPlayed]. A track never played has a null date.
//
// Parameters:
//   - resp: the response.
//   - id: the item ID.
func (c Catalog) userData(resp http.ResponseWriter, id string) {
	number, ok := c.trackAlbum(id)
	if !ok {
		resp.WriteHeader(http.StatusNotFound)

		return
	}

	data := map[string]any{"PlayCount": number, "LastPlayedDate": nil, "Played": number > 0, "Key": id}
	if number > 0 {
		data["LastPlayedDate"] = CatalogPlayed
	}

	writeJSON(resp, data)
}
