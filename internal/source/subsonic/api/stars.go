// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"fmt"
	"net/url"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// Starred holds the songs, albums and artists the server keeps as its user's favorites.
type Starred struct {
	// Artist are the starred artists.
	Artist []Artist `json:"artist"`
	// Album are the starred albums.
	Album []Album `json:"album"`
	// Song are the starred songs.
	Song []Song `json:"song"`
}

// Star marks songs, albums and artists as the user's favorites through star.
//
// See https://opensubsonic.netlify.app/docs/endpoints/star/ for the call.
//
// Parameters:
//   - ctx: bounds the call.
//   - via: where the request puts its parameters.
//   - refs: the IDs of the songs, albums and artists.
//
// Returns:
//   - error: the call failure.
func (c *Client) Star(ctx context.Context, via Encoding, refs *source.StarRefs) error {
	_, err := c.write(ctx, via, "star", starParams(refs))

	return err
}

// Starred returns the songs, albums and artists the server keeps as its user's favorites, through
// one getStarred2 call.
//
// See https://opensubsonic.netlify.app/docs/endpoints/getstarred2/ for the call.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - Starred: the favorites, in the server's order.
//   - error: an error for an answer without the list, or the call failure.
func (c *Client) Starred(ctx context.Context) (Starred, error) {
	resp, err := c.call(ctx, "getStarred2", nil)
	if err != nil {
		return Starred{}, err
	}

	if resp.Starred2 == nil {
		return Starred{}, fmt.Errorf("getStarred2: %w", errBadResponse)
	}

	return *resp.Starred2, nil
}

// Unstar unmarks songs, albums and artists as the user's favorites through unstar.
//
// See https://opensubsonic.netlify.app/docs/endpoints/unstar/ for the call.
//
// Parameters:
//   - ctx: bounds the call.
//   - via: where the request puts its parameters.
//   - refs: the IDs of the songs, albums and artists.
//
// Returns:
//   - error: the call failure.
func (c *Client) Unstar(ctx context.Context, via Encoding, refs *source.StarRefs) error {
	_, err := c.write(ctx, via, "unstar", starParams(refs))

	return err
}

// starParams returns the parameters of a star or unstar call: each song as an id, each album as
// an albumId and each artist as an artistId, as a client that browses by tags names them.
//
// Parameters:
//   - refs: the IDs.
//
// Returns:
//   - [url.Values]: the parameters.
func starParams(refs *source.StarRefs) url.Values {
	params := url.Values{}

	for key, ids := range map[string][]string{"id": refs.Tracks, "albumId": refs.Albums, "artistId": refs.Artists} {
		if len(ids) > 0 {
			params[key] = ids
		}
	}

	return params
}
