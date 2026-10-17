// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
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

// Timeline tells the server that the track with ratingKey is in state, which shows it on the
// server's dashboard or clears it. The report always puts the track at its start, because the
// server counts a play on its own once a reported position passes half of the track, and gofi
// counts the play itself through [MediaServer.Scrobble] by its own rules.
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
