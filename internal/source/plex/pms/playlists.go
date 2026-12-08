// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// Timeline states.
const (
	// TimelinePlaying shows a track as playing now.
	TimelinePlaying = "playing"
	// TimelineStopped clears a track from playing now.
	TimelineStopped = "stopped"
)

// libraryIdentifier names the library a scrobble marks an item played in.
const libraryIdentifier = "com.plexapp.plugins.library"

// The playlist sorts that are not also album sorts.
const (
	// latestChange sorts the most recently changed playlists first.
	latestChange = "updatedAt:desc"
	// earliestChange sorts the least recently changed playlists first.
	earliestChange = "updatedAt"
)

// Playlists returns one page of the server's audio playlists in an order the server sorts them in.
//
// It sends one request, which also returns the listing's total. They are the playlists of the
// account the token belongs to. The playlist listing takes the general filters, such as
// sort=lastViewedAt:desc, as https://developer.plex.tv/pms/#tag/Playlist/operation/playlistGetSlash
// documents. The sort parameter of a media query takes a field and :desc for a descending sort,
// as the Media Queries section there documents. The fields are the playlist's addedAt, titleSort
// and updatedAt.
//
// Parameters:
//   - ctx: bounds the call.
//   - query: the order, the newest first, by title or the latest change first, either way. Its
//     page is not read.
//   - start: how many playlists to skip.
//   - size: the most playlists to return, at least 1.
//
// Returns:
//   - []Metadata: the playlists, none past the end. A playlist's rating key selects its entries
//     in [MediaServer.PlaylistItems], and [Metadata.Art] names its image for [MediaServer.Image].
//   - int: the number of audio playlists.
//   - error: an error for a page that starts before the first item or has a size below 1, or
//     [catalog.ErrUnsupportedSort], both before any request, or the call failure. The server
//     does not sort playlists by their entries.
func (s *MediaServer) Playlists(
	ctx context.Context, query *catalog.PlaylistQuery, start, size int,
) ([]Metadata, int, error) {
	order, err := playlistOrder(query)
	if err != nil {
		return nil, 0, err
	}

	params := url.Values{"playlistType": {"audio"}, "sort": {order}}

	return s.pageAt(ctx, s.base.JoinPath("playlists"), params, start, size)
}

// PlaylistItems returns one page of a playlist's entries in playlist order, through one request
// that also returns the playlist's total. Entries come with their files, without their streams.
//
// Parameters:
//   - ctx: bounds the call.
//   - ratingKey: the playlist's rating key.
//   - start: how many entries to skip.
//   - size: the most entries to return, at least 1.
//
// Returns:
//   - []Metadata: the entries, none past the end.
//   - int: the number of entries in the playlist.
//   - error: an error before any request for a key that is not all digits or a page that starts
//     before the first item or has a size below 1, [ErrNotFound] for a playlist the server does
//     not have, or the call failure.
func (s *MediaServer) PlaylistItems(ctx context.Context, ratingKey string, start, size int) ([]Metadata, int, error) {
	err := checkKey(ratingKey)
	if err != nil {
		return nil, 0, err
	}

	return s.pageAt(ctx, s.base.JoinPath("playlists", ratingKey, "items"), url.Values{}, start, size)
}

// Timeline tells the server that the track with ratingKey is in state. That shows it on the
// server's dashboard or clears it. The report always puts the track at its start. The server
// counts a play on its own once a reported position passes half of the track, and gofi counts
// the play itself through [MediaServer.Scrobble] by its own rules.
//
// Parameters:
//   - ctx: bounds the call.
//   - ratingKey: the track's rating key.
//   - state: [TimelinePlaying] or [TimelineStopped].
//   - length: the track's length, or 0 when unknown.
//
// Returns:
//   - error: an error before any request for a key that is not all digits, [ErrExpired],
//     [ErrNotFound], [ErrBadResponse], or the redacted transport failure.
func (s *MediaServer) Timeline(ctx context.Context, ratingKey, state string, length time.Duration) error {
	err := checkKey(ratingKey)
	if err != nil {
		return err
	}

	target := s.base.JoinPath(":", "timeline")

	target.RawQuery = url.Values{
		"ratingKey": {ratingKey},
		"key":       {"/library/metadata/" + ratingKey},
		"state":     {state},
		"time":      {"0"},
		"duration":  {strconv.FormatInt(length.Milliseconds(), 10)},
	}.Encode()

	return s.call(ctx, target)
}

// Scrobble marks the track with ratingKey played once more, which adds one to its play count.
// The server records the play at the time of the call.
//
// Parameters:
//   - ctx: bounds the call.
//   - ratingKey: the track's rating key.
//
// Returns:
//   - error: an error before any request for a key that is not all digits, [ErrExpired],
//     [ErrNotFound], [ErrBadResponse], or the redacted transport failure.
func (s *MediaServer) Scrobble(ctx context.Context, ratingKey string) error {
	err := checkKey(ratingKey)
	if err != nil {
		return err
	}

	target := s.base.JoinPath(":", "scrobble")

	target.RawQuery = url.Values{"key": {ratingKey}, "identifier": {libraryIdentifier}}.Encode()

	return s.call(ctx, target)
}

// pageAt returns one page of the listing at a URL, through one request. A page of none is
// refused. Some servers read it as no limit, which is slow on a large listing.
//
// Parameters:
//   - ctx: bounds the call.
//   - target: the listing's URL, without a query.
//   - query: the listing's parameters, to which the page is added.
//   - start: how many items to skip.
//   - size: the most items to return, at least 1.
//
// Returns:
//   - []Metadata: the items, none past the end.
//   - int: the number of items the listing holds, as the server reports it.
//   - error: an error before any request for a page that starts before the first item or has a
//     size below 1, or the call failure.
func (s *MediaServer) pageAt(
	ctx context.Context, target *url.URL, query url.Values, start, size int,
) ([]Metadata, int, error) {
	err := checkPage(start, size)
	if err != nil {
		return nil, 0, err
	}

	query.Set("X-Plex-Container-Start", strconv.Itoa(start))
	query.Set("X-Plex-Container-Size", strconv.Itoa(size))

	target.RawQuery = query.Encode()

	var result listResponse

	err = GetJSON(ctx, s.http, s.id, http.MethodGet, target, s.token, &result)
	if err != nil {
		return nil, 0, err
	}

	items := result.MediaContainer.items()

	// A server that ignores the paging sends more than asked for, so the page is cut to size.
	return items[:min(len(items), size)], result.MediaContainer.TotalSize, nil
}

// playlistOrder returns the sort media query that lists the audio playlists in an order, either
// way.
//
// Parameters:
//   - query: the order and whether it runs the other way.
//
// Returns:
//   - string: the sort parameter, such as addedAt:desc.
//   - error: [catalog.ErrUnsupportedSort] for an order the server does not sort playlists in.
func playlistOrder(query *catalog.PlaylistQuery) (string, error) {
	var forward, backward string

	switch query.Sort {
	case catalog.PlaylistAdded:
		forward, backward = newestFirst, oldestAdded
	case catalog.PlaylistName:
		forward, backward = byTitle, byTitleBackward
	case catalog.PlaylistChanged:
		forward, backward = latestChange, earliestChange
	default:
		return "", fmt.Errorf("list playlists: %w: %s", catalog.ErrUnsupportedSort, query.Sort)
	}

	if query.Reversed {
		return backward, nil
	}

	return forward, nil
}

// call sends one request whose answer has nothing to read.
//
// Parameters:
//   - ctx: bounds the call.
//   - target: the URL.
//
// Returns:
//   - error: the call failure.
func (s *MediaServer) call(ctx context.Context, target *url.URL) error {
	resp, err := do(ctx, s.http, s.id, http.MethodGet, target, s.token)
	if err != nil {
		return err
	}

	_ = resp.Body.Close()

	return nil
}

// Art returns the server path of a playlist's image: its own poster, or else the composite the
// server builds from its entries' covers.
//
// Returns:
//   - string: the path, for [MediaServer.Image], or "" when the playlist has neither.
func (m *Metadata) Art() string {
	return cmp.Or(m.Thumb, m.Composite)
}
