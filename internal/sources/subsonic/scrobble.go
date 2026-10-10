// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"net/url"
	"strconv"
	"time"
)

// NowPlaying tells the server that the song with id started playing, through the scrobble call
// with submission=false. The server shows it as playing now and counts no play.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the song ID.
//
// Returns:
//   - error: an [*APIError], [ErrBadResponse], or the redacted transport failure.
func (c *Client) NowPlaying(ctx context.Context, id string) error {
	_, err := c.call(ctx, "scrobble", url.Values{"id": {id}, "submission": {"false"}})

	return err
}

// Scrobble tells the server that the song with id counts as played, through the scrobble call
// with submission=true. The server adds one to the song's play count and records at as when it
// was played, which keeps a play that waited in a queue at its own time.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the song ID.
//   - at: when the play started.
//
// Returns:
//   - error: an [*APIError], [ErrBadResponse], or the redacted transport failure.
func (c *Client) Scrobble(ctx context.Context, id string, at time.Time) error {
	_, err := c.call(ctx, "scrobble", url.Values{
		"id":         {id},
		"time":       {strconv.FormatInt(at.UnixMilli(), 10)},
		"submission": {"true"},
	})

	return err
}
