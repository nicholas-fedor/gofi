// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/cause"
)

// artistIndex is the getArtists result, which groups every artist under an index letter.
type artistIndex struct {
	// Index lists the groups in the server's order.
	Index []artistGroup `json:"index"`
}

// genreList is the getGenres result.
type genreList struct {
	// Genre lists the server's genres.
	Genre []Genre `json:"genre"`
}

// Genre is one genre of the server, with how many albums have it.
type Genre struct {
	// Value is the genre's name.
	Value string `json:"value"`
	// AlbumCount is how many albums have the genre.
	AlbumCount int `json:"albumCount"`
	// SongCount is how many songs have the genre.
	SongCount int `json:"songCount"`
}

// artistGroup is one index letter of the getArtists result.
type artistGroup struct {
	// Artist lists the group's artists in the server's order.
	Artist []Artist `json:"artist"`
}

// The getAlbumList2 lists, one for each album order, and the years that bound the byYear list.
const (
	// listNewest is the list that starts with the most recently added album.
	listNewest = "newest"
	// listByName is the list of albums by title.
	listByName = "alphabeticalByName"
	// listByArtist is the list of albums by album artist, and each artist's albums by title.
	listByArtist = "alphabeticalByArtist"
	// listByYear is the list of the albums released from fromYear to toYear, the oldest first when
	// fromYear is the lower, which servers refuse without both years.
	listByYear = "byYear"
	// listFrequent is the list that starts with the most played album, from which Navidrome leaves
	// out the albums never played.
	listFrequent = "frequent"
	// listRandom is a random list, shuffled again on every call.
	listRandom = "random"
	// listByGenre is the list of one genre's albums, in the server's order.
	listByGenre = "byGenre"
	// firstYear is the fromYear of the byYear list. It is 0 so that albums without a year, to which
	// servers give year 0, are listed first.
	firstYear = "0"
	// lastYear is the toYear of the byYear list, a year after every album's.
	lastYear = "9999"
	// typeParam is the getAlbumList2 parameter that selects the list.
	typeParam = "type"
)

// matchAll is the search3 query that matches everything. OpenSubsonic servers must answer an empty
// query with the whole library, and the spec spells it as two double quotes. Navidrome and Gonic
// both recognize that form, and Navidrome releases such as 0.55 recognize no other.
const matchAll = `""`

// listParams returns the getAlbumList2 parameters that select one genre's albums, one decade's in
// the byYear list, or every album in an order. A genre or a decade lists in the server's order,
// whatever order the query names.
//
// Parameters:
//   - query: the listing, whose genre, decade, and order are read.
//
// Returns:
//   - [url.Values]: the list type, with its genre or its years.
//   - error: [catalog.ErrUnsupportedSort] for an order with no list, or an order other than the
//     year run the other way, unless a genre or a decade is named.
func listParams(query *catalog.AlbumQuery) (url.Values, error) {
	switch {
	case query.Genre != "":
		return url.Values{typeParam: {listByGenre}, "genre": {query.Genre}}, nil
	case query.Decade != 0:
		return url.Values{
			typeParam: {listByYear}, "fromYear": {strconv.Itoa(query.Decade)},
			"toYear": {strconv.Itoa(query.Decade + catalog.DecadeYears - 1)},
		}, nil
	default:
		return orderParams(query)
	}
}

// orderParams returns the list type of every album in a query's order. Only the year list runs both
// ways, with the newest first for a fromYear past toYear.
//
// Parameters:
//   - query: the listing, whose order and direction are read.
//
// Returns:
//   - [url.Values]: the list type, with its years for the year order.
//   - error: [catalog.ErrUnsupportedSort] for an order with no list, or an order other than the
//     year run the other way.
func orderParams(query *catalog.AlbumQuery) (url.Values, error) {
	if query.Sort == catalog.SortYear {
		from, to := firstYear, lastYear
		if query.Reversed {
			from, to = lastYear, firstYear
		}

		return url.Values{typeParam: {listByYear}, "fromYear": {from}, "toYear": {to}}, nil
	}

	if query.Reversed {
		return nil, fmt.Errorf("getAlbumList2: %w: %s reversed", catalog.ErrUnsupportedSort, query.Sort)
	}

	var list string

	switch query.Sort {
	case catalog.SortAdded:
		list = listNewest
	case catalog.SortName:
		list = listByName
	case catalog.SortArtist:
		list = listByArtist
	case catalog.SortPlays:
		list = listFrequent
	case catalog.SortRandom:
		list = listRandom
	default:
		return nil, fmt.Errorf("getAlbumList2: %w: %s", catalog.ErrUnsupportedSort, query.Sort)
	}

	return url.Values{typeParam: {list}}, nil
}

// Genres returns the server's genres through one getGenres call, which API 1.9.0 brought.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - []Genre: the genres, in the server's order, or nil when it has none.
//   - error: the call failure.
func (c *Client) Genres(ctx context.Context) ([]Genre, error) {
	resp, err := c.call(ctx, "getGenres", url.Values{})
	if err != nil {
		return nil, err
	}

	if resp.Genres == nil {
		return nil, nil
	}

	return resp.Genres.Genre, nil
}

// Artists returns every artist on the server through one getArtists call, with the server's index
// groups joined into one list.
//
// The list keeps the server's order, by name without leading articles, which puts The Beatles under
// B. Sorting the list again by the raw name would undo that. The whole index arrives in one
// response, bounded like every other response, even for tens of thousands of artists.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - []Artist: the artists in the server's name order, or nil when the server has none.
//   - error: an error for an answer with no artist index, or the call failure.
func (c *Client) Artists(ctx context.Context) ([]Artist, error) {
	resp, err := c.call(ctx, "getArtists", nil)
	if err != nil {
		return nil, err
	}

	if resp.Artists == nil {
		return nil, fmt.Errorf("getArtists: %w", errBadResponse)
	}

	return flatten(resp.Artists.Index), nil
}

// ScanStatus asks the server how its library scan stands, through getScanStatus.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - ScanStatus: the scan's state, with the fields the server does not send at their zero values.
//   - error: a [cause.NotFound] failure from a server that lacks the method, or the call failure.
func (c *Client) ScanStatus(ctx context.Context) (ScanStatus, error) {
	resp, err := c.call(ctx, "getScanStatus", nil)
	if err == nil && resp.ScanStatus == nil {
		err = fmt.Errorf("getScanStatus: %w", errBadResponse)
	}

	if lacksMethod(err) {
		err = cause.Mark(err, cause.NotFound)
	}

	if err != nil {
		return ScanStatus{}, err
	}

	return *resp.ScanStatus, nil
}

// lacksMethod reports whether a call failed because the server does not have the method. The API has no
// error code for that. Some servers send HTTP 501. Some send a generic error, which may also be another
// failure of the one method. Others send a page that is not Subsonic's.
//
// The failure of an HTTP 404 needs no check here, since it is a [cause.NotFound] already.
//
// Parameters:
//   - err: the call failure, or nil.
//
// Returns:
//   - bool: whether the server answered so.
func lacksMethod(err error) bool {
	refusal, refused := errors.AsType[*APIError](err)
	if refused {
		return refusal.Code == codeGeneric
	}

	status, failed := errors.AsType[*cause.StatusError](err)
	if failed {
		return status.Code == http.StatusNotImplemented
	}

	return errors.Is(err, errBadResponse)
}

// flatten joins the index groups into one list with one allocation. The list is in group order
// and then in the order within each group.
//
// Parameters:
//   - groups: the index groups.
//
// Returns:
//   - []Artist: every artist of every group, or nil when the groups hold none.
func flatten(groups []artistGroup) []Artist {
	total := 0

	for _, group := range groups {
		total += len(group.Artist)
	}

	if total == 0 {
		return nil
	}

	artists := make([]Artist, 0, total)

	for _, group := range groups {
		artists = append(artists, group.Artist...)
	}

	return artists
}

// Songs returns one page of every song on the server, through a search3 call with the empty query
// that OpenSubsonic servers answer with the whole library.
//
// The server lists the songs in its natural order, such as the order it scanned them in, not by
// artist. The Subsonic API has no song listing that sorts by artist and pages, so the server's own
// order is the best one call can give.
//
// Parameters:
//   - ctx: bounds the call.
//   - offset: how many songs to skip, where below 0 counts as 0.
//   - count: the page size, clamped to 1 through 500. A caller that wants more pages on with
//     offset.
//
// Returns:
//   - []Song: the page, shorter than the clamped count at the end of the library, and nil past
//     it.
//   - error: the call failure.
func (c *Client) Songs(ctx context.Context, offset, count int) ([]Song, error) {
	limit := min(max(count, 1), maxPage)

	// The artist and album counts are sent as 0, because search3 reads a missing count as 20.
	params := url.Values{
		"query":       {matchAll},
		"artistCount": {"0"},
		"albumCount":  {"0"},
		"songCount":   {strconv.Itoa(limit)},
		"songOffset":  {strconv.Itoa(max(offset, 0))},
	}

	resp, err := c.call(ctx, "search3", params)
	if err != nil {
		return nil, err
	}

	if resp.SearchResult3 == nil {
		return nil, nil
	}

	return head(resp.SearchResult3.Song, limit), nil
}
