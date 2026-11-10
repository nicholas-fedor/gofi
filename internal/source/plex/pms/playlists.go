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

// Playlists returns one page of the server's audio playlists through a single request with the
// listing's total. They are the playlists of the account the token belongs to.
//
// Parameters:
//   - ctx: bounds the call.
//   - start: how many playlists to skip.
//   - size: the most playlists to return, at least 1.
//
// Returns:
//   - []Metadata: the playlists, none past the end. A playlist's rating key selects its entries
//     in [MediaServer.PlaylistItems], and [Metadata.Art] names its image for [MediaServer.Image].
//   - int: the number of audio playlists.
//   - error: [ErrBadPage] before any request, or the call failure.
func (s *MediaServer) Playlists(ctx context.Context, start, size int) ([]Metadata, int, error) {
	return s.pageAt(ctx, s.base.JoinPath("playlists"), url.Values{"playlistType": {"audio"}}, start, size)
}

// PlaylistItems returns one page of a playlist's entries in playlist order, through a single
// request with the playlist's total. Entries come with their files, without their streams.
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
//   - error: [ErrBadKey] or [ErrBadPage] before any request, [ErrNotFound] for a playlist the
//     server does not have, or the call failure.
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
//   - error: [ErrBadKey] before any request, [ErrExpired], [ErrNotFound], [ErrBadResponse], or the
//     redacted transport failure.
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
//   - error: [ErrBadKey] before any request, [ErrExpired], [ErrNotFound], [ErrBadResponse], or the
//     redacted transport failure.
func (s *MediaServer) Scrobble(ctx context.Context, ratingKey string) error {
	err := checkKey(ratingKey)
	if err != nil {
		return err
	}

	target := s.base.JoinPath(":", "scrobble")

	target.RawQuery = url.Values{"key": {ratingKey}, "identifier": {libraryIdentifier}}.Encode()

	return s.call(ctx, target)
}

// pageAt returns one page of the listing at target, through a single request. A page of none
// is refused. Some servers read it as no limit, which is slow on a large listing.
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
//   - error: [ErrBadPage] before any request, or the call failure.
func (s *MediaServer) pageAt(
	ctx context.Context, target *url.URL, query url.Values, start, size int,
) ([]Metadata, int, error) {
	if start < 0 || size < 1 {
		return nil, 0, fmt.Errorf("%d items from %d: %w", size, start, ErrBadPage)
	}

	query.Set("X-Plex-Container-Start", strconv.Itoa(start))
	query.Set("X-Plex-Container-Size", strconv.Itoa(size))

	target.RawQuery = query.Encode()

	var result listResponse

	err := GetJSON(ctx, s.http, s.id, http.MethodGet, target, s.token, &result)
	if err != nil {
		return nil, 0, err
	}

	items := result.MediaContainer.items()

	// A server that ignores the paging sends more than asked for, so the page is cut to size.
	return items[:min(len(items), size)], result.MediaContainer.TotalSize, nil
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
