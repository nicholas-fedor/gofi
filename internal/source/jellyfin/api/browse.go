// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// NameID names an artist together with the ID of its artist item, as [Item] lists an item's
// artists.
//
//nolint:tagliatelle // The Jellyfin wire format uses PascalCase.
type NameID struct {
	// ID identifies the artist item.
	ID string `json:"Id"`
	// Name is the artist's name.
	Name string `json:"Name"`
}

// MediaStream is one stream of a track's file, as [Item] lists them.
//
//nolint:tagliatelle // The Jellyfin wire format uses PascalCase.
type MediaStream struct {
	// Type is the kind of stream, such as Audio or Lyric.
	Type string `json:"Type"`
	// Codec is the stream's codec, such as "flac", or "".
	Codec string `json:"Codec"`
	// BitDepth is the number of bits per sample, or 0.
	BitDepth int `json:"BitDepth"`
	// SampleRate is the number of samples per second, or 0.
	SampleRate int `json:"SampleRate"`
	// BitRate is the stream's bitrate in bits per second, or 0. When an audio file's stream has no
	// bitrate, the server gives the file's average. A FLAC file's stream has none.
	BitRate int `json:"BitRate"`
}

// Item types the listings request.
const (
	// typeAlbum is the item type of albums.
	typeAlbum = "MusicAlbum"
	// typeAudio is the item type of tracks.
	typeAudio = "Audio"
	// streamAudio is the type of an audio stream, which Jellyfin spells as it spells the item
	// type of tracks.
	streamAudio = typeAudio
)

// Optional fields the requests list, beyond the ones the server sends unasked. Genres,
// DateCreated and SortName come from the item's own record. MediaStreams costs a lookup of each item's
// streams, so only requests that return a bounded number of tracks list it.
const (
	// listedFields requests an item's genres, when the server added it and the name it sorts
	// under. The album listings request them, and so does a page of the whole track listing. That
	// page skips the streams. Its tracks have their container but no bit depth or sample rate.
	listedFields = "Genres,DateCreated,SortName"
	// trackFields asks for a track's genres and its streams, which give its bit depth and sample
	// rate. The requests for an album's tracks and for a search's tracks list them.
	trackFields = "Genres,MediaStreams"
)

// Albums returns one page of the user's albums in the order page.Sort names. The albums have
// their genres and when the server added them. The server sorts an album artist's albums too,
// so page.Artist selects them in the same order, and so do page.Genre and page.Decade. A random
// order is shuffled again on every call.
//
// Parameters:
//   - ctx: bounds the call.
//   - userID: the user whose library is listed.
//   - page: the page, whose Artist is the ID of the album artist whose albums to list, or ""
//     for every album, and whose Genre and Decade keep to one genre or decade where set.
//
// Returns:
//   - []Item: the albums, fewer than page.Limit only at the end of the listing.
//   - int: how many albums the whole listing holds.
//   - error: [catalog.ErrUnsupportedSort] for a value that is not an order, or a random order
//     run the other way, which sends no request. Otherwise the call failure.
func (c *Client) Albums(ctx context.Context, userID string, page catalog.AlbumQuery) ([]Item, int, error) {
	sortBy, sortOrder, err := albumOrder(&page)
	if err != nil {
		return nil, 0, err
	}

	query := listQuery(userID, typeAlbum)
	query.Set("SortBy", sortBy)
	query.Set("SortOrder", sortOrder)
	query.Set("StartIndex", strconv.Itoa(page.Offset))
	query.Set("Limit", strconv.Itoa(page.Limit))
	query.Set("EnableTotalRecordCount", "true")
	query.Set("Fields", listedFields)

	if page.Artist != "" {
		query.Set("AlbumArtistIds", page.Artist)
	}

	if page.Genre != "" {
		query.Set("Genres", page.Genre)
	}

	if page.Decade != 0 {
		query.Set("Years", decadeYears(page.Decade))
	}

	var result itemsResult

	err = c.getJSON(ctx, "/Items", query, &result)
	if err != nil {
		return nil, 0, fmt.Errorf("albums: %w", err)
	}

	return result.Items, result.TotalRecordCount, nil
}

// AlbumGenres returns the genres of the user's albums, by name.
//
// Parameters:
//   - ctx: bounds the call.
//   - userID: the user whose library is listed.
//
// Returns:
//   - []string: the genres, in the server's name order.
//   - error: the call failure.
func (c *Client) AlbumGenres(ctx context.Context, userID string) ([]string, error) {
	query := listQuery(userID, typeAlbum)
	query.Set("SortBy", "SortName")

	var result itemsResult

	err := c.getJSON(ctx, "/Genres", query, &result)
	if err != nil {
		return nil, fmt.Errorf("album genres: %w", err)
	}

	names := make([]string, 0, len(result.Items))
	for i := range result.Items {
		names = append(names, result.Items[i].Name)
	}

	return names, nil
}

// AlbumYears returns the years the user's albums come from, through the legacy filters the
// server lists for them.
//
// Parameters:
//   - ctx: bounds the call.
//   - userID: the user whose library is listed.
//
// Returns:
//   - []int: the years, in the server's order.
//   - error: the call failure.
func (c *Client) AlbumYears(ctx context.Context, userID string) ([]int, error) {
	var filters struct {
		// Years are the years the albums come from.
		Years []int `json:"Years"` //nolint:tagliatelle // The Jellyfin wire format names it so.
	}

	err := c.getJSON(ctx, "/Items/Filters", listQuery(userID, typeAlbum), &filters)
	if err != nil {
		return nil, fmt.Errorf("album years: %w", err)
	}

	return filters.Years, nil
}

// AlbumTracks returns an album's tracks in disc and track order, with their genres and
// streams. The request covers the whole album, because the server keeps the tracks of an album
// stored in disc folders below those folders rather than below the album.
//
// Parameters:
//   - ctx: bounds the call.
//   - userID: the user whose library is listed.
//   - albumID: the album's item ID.
//
// Returns:
//   - []Item: the tracks.
//   - error: [ErrNotFound] for an empty album ID, which sends no request. Otherwise the call
//     failure.
func (c *Client) AlbumTracks(ctx context.Context, userID, albumID string) ([]Item, error) {
	if albumID == "" {
		// Without a parent, the server would list every track in the library.
		return nil, fmt.Errorf("album tracks: %w", ErrNotFound)
	}

	query := listQuery(userID, typeAudio)
	query.Set("ParentId", albumID)
	// SortName orders the tracks that have no disc or track number.
	query.Set("SortBy", "ParentIndexNumber,IndexNumber,SortName")
	query.Set("EnableTotalRecordCount", "false")
	query.Set("Fields", trackFields)

	var result itemsResult

	err := c.getJSON(ctx, "/Items", query, &result)
	if err != nil {
		return nil, fmt.Errorf("album tracks: %w", err)
	}

	return result.Items, nil
}

// listQuery returns the /Items parameters every listing shares. A listing covers everything
// below its parent.
//
// Parameters:
//   - userID: the user whose library is listed.
//   - itemType: the item type to list, such as MusicAlbum for albums.
//
// Returns:
//   - [url.Values]: the parameters.
func listQuery(userID, itemType string) url.Values {
	query := userQuery(userID)
	query.Set("IncludeItemTypes", itemType)
	query.Set("Recursive", "true")

	return query
}

// userQuery returns the parameters every request about the user's library shares. They leave
// out images and user data, which the server would otherwise look up for every item.
//
// Parameters:
//   - userID: the user.
//
// Returns:
//   - [url.Values]: the parameters.
func userQuery(userID string) url.Values {
	return url.Values{
		"userId":         {userID},
		"EnableImages":   {"false"},
		"EnableUserData": {"false"},
	}
}

// AlbumArtists returns one page of the user's album artists in the page's order, by name or by
// when the server added each, either way. The request leaves out item counts, which the server
// would work out for every artist on the page. [Item.AlbumCount] is then 0 unless the server
// sends it anyway.
//
// Parameters:
//   - ctx: bounds the call.
//   - userID: the user whose library is listed.
//   - page: the page and its order.
//
// Returns:
//   - []Item: the artists, fewer than the page's limit only at the end of the listing. An ID
//     selects that artist's albums in [Client.Albums].
//   - int: how many artists the whole listing holds.
//   - error: [catalog.ErrUnsupportedSort] for an order the server cannot list in, or the call
//     failure.
func (c *Client) AlbumArtists(ctx context.Context, userID string, page *catalog.ArtistQuery) ([]Item, int, error) {
	sortBy, sortOrder, err := artistOrder(page)
	if err != nil {
		return nil, 0, err
	}

	// The artist listing takes no Recursive parameter, because it always covers the library.
	query := userQuery(userID)
	query.Set("SortBy", sortBy)
	query.Set("SortOrder", sortOrder)

	items, total, err := c.page(ctx, "/Artists/AlbumArtists", query, page.Offset, page.Limit)
	if err != nil {
		return nil, 0, fmt.Errorf("album artists: %w", err)
	}

	return items, total, nil
}

// Tracks returns one page of the user's tracks in the query's order. The request lists the
// tracks' genres and when the server added each, on top of the fields the server sends unasked.
// It leaves out their streams, so each track's format is its container alone.
//
// Parameters:
//   - ctx: bounds the call.
//   - userID: the user whose library is listed.
//   - page: the page and its order.
//
// Returns:
//   - []Item: the tracks, fewer than the page's limit only at the end of the listing.
//   - int: how many tracks the whole listing holds.
//   - error: [catalog.ErrUnsupportedSort] for a value that is not an order, or the call failure.
func (c *Client) Tracks(ctx context.Context, userID string, page *catalog.TrackQuery) ([]Item, int, error) {
	sortBy, sortOrder, err := trackOrder(page)
	if err != nil {
		return nil, 0, err
	}

	query := listQuery(userID, typeAudio)
	query.Set("SortBy", sortBy)
	query.Set("SortOrder", sortOrder)
	query.Set("Fields", listedFields)

	items, total, err := c.page(ctx, "/Items", query, page.Offset, page.Limit)
	if err != nil {
		return nil, 0, fmt.Errorf("tracks: %w", err)
	}

	return items, total, nil
}

// page requests one page of a listing, counted in full.
//
// Parameters:
//   - ctx: bounds the call.
//   - path: the API path of the listing.
//   - query: the listing's parameters, which are changed.
//   - offset: how many items of the listing come before the page.
//   - limit: the most items on the page.
//
// Returns:
//   - []Item: the items on the page.
//   - int: how many items the whole listing holds.
//   - error: the call failure.
func (c *Client) page(ctx context.Context, path string, query url.Values, offset, limit int) ([]Item, int, error) {
	query.Set("StartIndex", strconv.Itoa(offset))
	query.Set("Limit", strconv.Itoa(limit))
	query.Set("EnableTotalRecordCount", "true")

	var result itemsResult

	err := c.getJSON(ctx, path, query, &result)
	if err != nil {
		return nil, 0, err
	}

	return result.Items, result.TotalRecordCount, nil
}

// decadeYears returns the years of a decade as the Years parameter lists them.
//
// Parameters:
//   - first: the decade's first year, such as 1990.
//
// Returns:
//   - string: the years, comma separated, such as 1990,1991,…,1999.
func decadeYears(first int) string {
	years := make([]string, 0, catalog.DecadeYears)
	for year := first; year < first+catalog.DecadeYears; year++ {
		years = append(years, strconv.Itoa(year))
	}

	return strings.Join(years, ",")
}
