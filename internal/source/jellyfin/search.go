// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
)

// searchCall is one of the requests a search sends.
type searchCall struct {
	// items receives the matches.
	items *[]Item
	// query holds the request's parameters.
	query url.Values
	// kind names what the request finds, such as albums, for errors.
	kind string
	// path is the API path.
	path string
	// limit is the most matches kept, however many the server sends.
	limit int
}

// Limits are the most matches of each kind a search returns. A limit of zero or less skips its
// kind, whose request is not sent.
type Limits struct {
	// Artists is the most album artists.
	Artists int
	// Albums is the most albums.
	Albums int
	// Tracks is the most tracks.
	Tracks int
}

// searchKinds is how many kinds of match a search finds: album artists, albums and tracks.
const searchKinds = 3

// Search finds the user's album artists, albums and tracks whose names match query. It sends
// the three requests at once. The first to fail cancels the others. Its error is the one
// returned, so the cancellations it causes never hide what went wrong.
//
// Parameters:
//   - ctx: bounds the calls.
//   - userID: the user whose library is searched.
//   - query: the search text, sent with its spaces trimmed and runs of spaces joined. A blank
//     query matches nothing and sends no request.
//   - limit: the most matches of each kind. Zero or less matches nothing and sends no request.
//
// Returns:
//   - artists: the matching album artists, whose IDs select their albums in [Client.Albums].
//   - albums: the matching albums, with their genres and when the server added them.
//   - tracks: the matching tracks, with their genres and streams.
//   - err: the first failure.
//
//nolint:nonamedreturns // Same-type returns need names.
func (c *Client) Search(
	ctx context.Context, userID, query string, limit int,
) (artists, albums, tracks []Item, err error) {
	return c.SearchWithin(ctx, userID, query, Limits{Artists: limit, Albums: limit, Tracks: limit})
}

// SearchWithin finds the user's matches as Search does, with a limit for each kind. It sends
// only the requests of the kinds whose limit is above zero, such as the albums' request alone
// for a search of albums.
//
// Parameters:
//   - ctx: bounds the calls.
//   - userID: the user whose library is searched.
//   - query: the search text. A blank query matches nothing and sends no request.
//   - limits: the most matches of each kind.
//
// Returns:
//   - artists: the matching album artists, or none when their limit skips them.
//   - albums: the matching albums, or none when their limit skips them.
//   - tracks: the matching tracks, or none when their limit skips them.
//   - err: the first failure.
//
//nolint:nonamedreturns // Same-type returns need names.
func (c *Client) SearchWithin(
	ctx context.Context, userID, query string, limits Limits,
) (artists, albums, tracks []Item, err error) {
	term := strings.Join(strings.Fields(query), " ")
	if term == "" {
		return nil, nil, nil, nil
	}

	calls := make([]searchCall, 0, searchKinds)

	if limits.Artists > 0 {
		// The artist listing takes no Recursive parameter, because it always covers the library.
		calls = append(calls, searchCall{
			items: &artists, query: withSearch(userQuery(userID), term, limits.Artists), kind: "artists",
			path: "/Artists/AlbumArtists", limit: limits.Artists,
		})
	}

	if limits.Albums > 0 {
		albumQuery := withSearch(listQuery(userID, typeAlbum), term, limits.Albums)
		albumQuery.Set("Fields", albumFields)

		calls = append(calls, searchCall{
			items: &albums, query: albumQuery, kind: "albums", path: "/Items", limit: limits.Albums,
		})
	}

	if limits.Tracks > 0 {
		trackQuery := withSearch(listQuery(userID, typeAudio), term, limits.Tracks)
		trackQuery.Set("Fields", trackFields)

		calls = append(calls, searchCall{
			items: &tracks, query: trackQuery, kind: "tracks", path: "/Items", limit: limits.Tracks,
		})
	}

	if len(calls) == 0 {
		return nil, nil, nil, nil
	}

	err = c.searchAll(ctx, calls)
	if err != nil {
		return nil, nil, nil, err
	}

	return artists, albums, tracks, nil
}

// searchAll sends calls at once and fills each call's items. The first call to fail cancels
// the others. Every call has ended when searchAll returns.
//
// Parameters:
//   - ctx: bounds the calls.
//   - calls: the requests.
//
// Returns:
//   - error: the first failure, naming its call's kind.
func (c *Client) searchAll(ctx context.Context, calls []searchCall) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		wg      sync.WaitGroup
		once    sync.Once
		failure error
	)

	for _, call := range calls {
		wg.Go(func() {
			var result itemsResult

			err := c.getJSON(ctx, call.path, call.query, &result)
			if err != nil {
				once.Do(func() {
					failure = fmt.Errorf("search %s: %w", call.kind, err)

					cancel()
				})

				return
			}

			// A server that ignores the limit sends more, so the matches are cut to it.
			*call.items = result.Items[:min(len(result.Items), call.limit)]
		})
	}

	wg.Wait()

	return failure
}

// withSearch turns a listing's parameters into a search's. The server ranks the matches by
// relevance and skips counting them all.
//
// Parameters:
//   - query: the listing's parameters, which are changed.
//   - term: the search text.
//   - limit: the most matches.
//
// Returns:
//   - [url.Values]: query.
func withSearch(query url.Values, term string, limit int) url.Values {
	query.Set("searchTerm", term)
	query.Set("Limit", strconv.Itoa(limit))
	query.Set("EnableTotalRecordCount", "false")

	return query
}
