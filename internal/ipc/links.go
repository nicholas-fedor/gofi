// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// linksParams names links to play, such as YouTube videos and playlists.
type linksParams struct {
	// Links are the links, in order. They are public page links, never signed media URLs.
	Links []string `json:"links"`
}

// PlayLinks replaces the queue with what the links name, such as a YouTube video or playlist,
// which the instance resolves, and plays it.
//
// Parameters:
//   - ctx: bounds the call, which waits while the instance reads the links.
//   - links: the links, in order.
//
// Returns:
//   - error: the call failure, such as no source that plays the links.
func (c *Client) PlayLinks(ctx context.Context, links []string) error {
	return c.call(ctx, methodPlayLinks, linksParams{Links: links}, nil)
}

// playLinks replaces the queue with what the links name and plays it, from the track the first
// link names to start at, once it opens, as playItems waits for.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: the links.
//
// Returns:
//   - error: an invalid params error for no links or links that name nothing to play, the
//     resolve or controller failure, or why nothing opened.
func (s *Server) playLinks(ctx context.Context, params linksParams) error {
	if len(params.Links) == 0 {
		return &Error{Message: "no links", Code: CodeInvalidParams}
	}

	tracks, start, err := s.items.Links(ctx, params.Links)
	if err != nil {
		return fmt.Errorf("read links: %w", err)
	}

	items := make([]playback.Item, 0, len(tracks))
	for i := range tracks {
		items = append(items, playback.ItemOf(tracks[i]))
	}

	if len(items) == 0 {
		return &Error{Message: "the links name nothing to play", Code: CodeInvalidParams}
	}

	return s.playItems(ctx, items, min(max(start, 0), len(items)-1))
}
