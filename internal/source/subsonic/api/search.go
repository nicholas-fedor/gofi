// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Artist is one artist on the server, as search3 and getArtists describe it.
type Artist struct {
	// ID identifies the artist on the server.
	ID string `json:"id"`
	// Name is the artist's name.
	Name string `json:"name"`
	// Starred is when the user marked the artist as a favorite in ISO 8601, or "" for an artist that is no
	// favorite. It stays text so that a server's odd date cannot fail the whole response.
	Starred string `json:"starred"`
	// AlbumCount is how many albums the server holds by the artist, or 0 when it does not say.
	AlbumCount int `json:"albumCount"`
}

// Result is what one search found, each kind in the order the server ranks it.
type Result struct {
	// Artists lists the matching artists.
	Artists []Artist
	// Albums lists the matching albums.
	Albums []Album
	// Songs lists the matching songs.
	Songs []Song
}

// StarredAt returns when the user marked the artist as a favorite.
//
// Returns:
//   - [time.Time]: the time, or the zero time for an artist that is no favorite or a date that is
//     not RFC 3339.
func (a *Artist) StarredAt() time.Time {
	return parseDate(a.Starred)
}

// Search finds the artists, albums and songs that match query, through one search3 call.
//
// Parameters:
//   - ctx: bounds the call.
//   - query: what to look for. A blank query matches nothing and sends no request.
//   - artists: the most artists to return, at most 500, where 0 skips artists.
//   - albums: the most albums to return, at most 500, where 0 skips albums.
//   - songs: the most songs to return, at most 500, where 0 skips songs.
//
// Returns:
//   - Result: the matches, empty when nothing matched.
//   - error: the call failure.
func (c *Client) Search(ctx context.Context, query string, artists, albums, songs int) (Result, error) {
	text := strings.TrimSpace(query)
	artistCount, albumCount, songCount := searchCount(artists), searchCount(albums), searchCount(songs)

	if text == "" || artistCount+albumCount+songCount == 0 {
		return Result{}, nil
	}

	// Each count is sent even when it is 0, because search3 reads a missing count as 20.
	params := url.Values{
		"query":       {text},
		"artistCount": {strconv.Itoa(artistCount)},
		"albumCount":  {strconv.Itoa(albumCount)},
		"songCount":   {strconv.Itoa(songCount)},
	}

	resp, err := c.call(ctx, "search3", params)
	if err != nil {
		return Result{}, err
	}

	found := resp.SearchResult3
	if found == nil {
		return Result{}, nil
	}

	return Result{
		Artists: head(found.Artist, artistCount),
		Albums:  head(found.Album, albumCount),
		Songs:   head(found.Song, songCount),
	}, nil
}

// searchCount bounds a search3 count to the most one call may request.
//
// Parameters:
//   - count: the count the caller asked for.
//
// Returns:
//   - int: count within 0 through 500.
func searchCount(count int) int {
	return min(max(count, 0), maxPage)
}
