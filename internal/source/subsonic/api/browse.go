// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// Album is one album on the server, as the ID3 browse and search calls describe it.
type Album struct {
	// ID identifies the album on the server.
	ID string `json:"id"`
	// Name is the album title.
	Name string `json:"name"`
	// Artist is the album artist.
	Artist string `json:"artist"`
	// ArtistID identifies the album artist, or "" when the server does not say.
	ArtistID string `json:"artistId"`
	// Genre is the album's genre, or "".
	Genre string `json:"genre"`
	// Created is when the server added the album in ISO 8601, or "". It stays text so that a
	// server's odd date cannot fail the whole response.
	Created string `json:"created"`
	// Year is the release year, or 0.
	Year int `json:"year"`
	// SongCount is how many songs the album holds.
	SongCount int `json:"songCount"`
	// Duration is the album's length in seconds.
	Duration int `json:"duration"`
	// PlayCount is how many times the album was played, or 0 when the server does not say.
	PlayCount int `json:"playCount"`
}

// albumList is the getAlbumList2 result.
type albumList struct {
	// Album lists one page of albums.
	Album []Album `json:"album"`
}

// albumWithSongs is the getAlbum result, which holds the album's own fields beside its songs.
type albumWithSongs struct {
	// Album holds the album's own fields, or nil when the server sent none.
	*Album

	// Song lists the album's songs in the server's order.
	Song []Song `json:"song"`
}

// artistWithAlbums is the getArtist result, of which gofi reads only the albums.
type artistWithAlbums struct {
	// Album lists every album of the artist.
	Album []Album `json:"album"`
}

// Album list paging.
const (
	// TotalUnknown is the total [Client.AlbumList] reports when the server does not send one.
	TotalUnknown = -1
	// maxPage is the most items one list or search call asks for, which is the getAlbumList2
	// limit.
	maxPage = 500
	// totalHeader is the response header in which Navidrome sends a list's total.
	totalHeader = "X-Total-Count"
)

// Added returns when the server added the album.
//
// Returns:
//   - [time.Time]: the time, or the zero time when the server did not say or sent a date that
//     is not RFC 3339.
func (a Album) Added() time.Time {
	return parseDate(a.Created)
}

// Length returns the album's length.
//
// Returns:
//   - [time.Duration]: the length, or 0 when unknown, negative or too long for a duration.
func (a Album) Length() time.Duration {
	length, ok := audio.FrameTime(int64(a.Duration), 1)
	if !ok {
		return 0
	}

	return length
}

// Album returns an album and its songs in the server's order, which is by disc and then by
// track.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the album ID.
//
// Returns:
//   - Album: the album.
//   - []Song: the album's songs.
//   - error: [ErrNotFound] for an album the server does not have, [ErrBadResponse] for an
//     answer without the album, or the call failure.
func (c *Client) Album(ctx context.Context, id string) (Album, []Song, error) {
	resp, err := c.call(ctx, "getAlbum", url.Values{"id": {id}})
	if err != nil {
		return Album{}, nil, err
	}

	if resp.Album == nil || resp.Album.Album == nil {
		return Album{}, nil, fmt.Errorf("getAlbum: %w", ErrBadResponse)
	}

	return *resp.Album.Album, resp.Album.Song, nil
}

// AlbumList returns one page of the album list in an order through getAlbumList2: the
// [ListNewest], [ListByName], [ListByArtist], [ListByYear], [ListFrequent] or [ListRandom] list.
// The byYear list spans every year, oldest first.
//
// Parameters:
//   - ctx: bounds the call.
//   - sort: the order of the list.
//   - offset: how many albums to skip, where below 0 counts as 0.
//   - size: the page size, clamped to 1 through 500.
//
// Returns:
//   - []Album: the page, shorter than size at the end of the list.
//   - int: how many albums the list holds, from the x-total-count header Navidrome sends. It
//     is [TotalUnknown] when the server sends none.
//   - error: [catalog.ErrUnsupportedSort] for a value that names no order, which sends no
//     request. Otherwise the call failure.
func (c *Client) AlbumList(ctx context.Context, sort catalog.AlbumSort, offset, size int) ([]Album, int, error) {
	params, err := listParams(sort)
	if err != nil {
		return nil, 0, err
	}

	limit := min(max(size, 1), maxPage)

	params.Set("size", strconv.Itoa(limit))
	params.Set("offset", strconv.Itoa(max(offset, 0)))

	resp, err := c.call(ctx, "getAlbumList2", params)
	if err != nil {
		return nil, 0, err
	}

	total := listTotal(resp.header)

	if resp.AlbumList2 == nil {
		return nil, total, nil
	}

	return head(resp.AlbumList2.Album, limit), total, nil
}

// Artist returns every album of an artist, in the server's order.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the artist ID.
//
// Returns:
//   - []Album: the artist's albums.
//   - error: [ErrNotFound] for an artist the server does not have, [ErrBadResponse] for an
//     answer without the artist, or the call failure.
func (c *Client) Artist(ctx context.Context, id string) ([]Album, error) {
	resp, err := c.call(ctx, "getArtist", url.Values{"id": {id}})
	if err != nil {
		return nil, err
	}

	if resp.Artist == nil {
		return nil, fmt.Errorf("getArtist: %w", ErrBadResponse)
	}

	return resp.Artist.Album, nil
}

// head returns at most limit items from the front of items, so a server that sends more than
// it was asked for cannot overfill a page.
//
// Parameters:
//   - items: the items.
//   - limit: the most items to keep.
//
// Returns:
//   - []T: the first items, or nil when there are none or limit is below 1.
func head[T any](items []T, limit int) []T {
	if limit < 1 || len(items) == 0 {
		return nil
	}

	return items[:min(len(items), limit)]
}

// listTotal reads the list total a server sent in the x-total-count header.
//
// Parameters:
//   - header: the response headers.
//
// Returns:
//   - int: the total, or [TotalUnknown] when the header is missing or does not hold a count.
func listTotal(header http.Header) int {
	total, err := strconv.Atoi(header.Get(totalHeader))
	if err != nil || total < 0 {
		return TotalUnknown
	}

	return total
}

// parseDate reads a date the server sends in ISO 8601, such as when it added an album.
//
// Parameters:
//   - date: the date as the server sent it, or "".
//
// Returns:
//   - [time.Time]: the time, or the zero time for "" or a date that is not RFC 3339.
func parseDate(date string) time.Time {
	parsed, err := time.Parse(time.RFC3339Nano, date)
	if err != nil {
		return time.Time{}
	}

	return parsed
}
