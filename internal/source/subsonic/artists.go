// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"fmt"
)

// artistIndex is the getArtists result, which groups every artist under an index letter.
type artistIndex struct {
	// Index lists the groups in the server's order.
	Index []artistGroup `json:"index"`
}

// artistGroup is one index letter of the getArtists result.
type artistGroup struct {
	// Artist lists the group's artists in the server's order.
	Artist []Artist `json:"artist"`
}

// Artists returns every artist on the server through one getArtists call, with the server's
// index groups joined into one list.
//
// The list keeps the server's order, which is by name with leading articles such as The
// ignored. So The Beatles sorts under B. Sorting it again by the raw name would undo that. The
// whole index arrives in one response, bounded like every other response. So even a library of
// tens of thousands of artists takes a single request.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - []Artist: the artists in the server's name order, or nil when the server has none.
//   - error: [ErrBadResponse] for an answer without the artist index, or the call failure.
func (c *Client) Artists(ctx context.Context) ([]Artist, error) {
	resp, err := c.call(ctx, "getArtists", nil)
	if err != nil {
		return nil, err
	}

	if resp.Artists == nil {
		return nil, fmt.Errorf("getArtists: %w", ErrBadResponse)
	}

	return flatten(resp.Artists.Index), nil
}

// flatten joins the index groups into one list with a single allocation. The list is in group
// order and then in the order within each group.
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
