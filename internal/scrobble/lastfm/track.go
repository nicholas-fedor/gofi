// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Scrobble is one play: a track and when it started.
type Scrobble struct {
	// At is when the play started, which now playing leaves out.
	At time.Time
	// Artist is the track artist.
	Artist string
	// Title is the track title.
	Title string
	// Album is the album name, or "".
	Album string
	// Length is the track's length, or 0 when unknown.
	Length time.Duration
}

// scrobbleResult is the answer to track.scrobble. Last.fm sends one scrobble as an object and
// several as a list, so the scrobbles stay raw until [scrobbleResult.ignored] reads them.
type scrobbleResult struct {
	// Scrobbles holds the outcome of each scrobble.
	Scrobbles scrobbleBody `json:"scrobbles"`
}

// scrobbleBody holds the outcomes of a track.scrobble call.
type scrobbleBody struct {
	// Scrobble is the outcome of one scrobble, or a list of them.
	Scrobble json.RawMessage `json:"scrobble"`
}

// outcome is what Last.fm did with one scrobble.
type outcome struct {
	// IgnoredMessage says why it was ignored, with code 0 for accepted.
	IgnoredMessage ignoredMessage `json:"ignoredMessage"`
}

// ignoredMessage says why Last.fm ignored a scrobble.
type ignoredMessage struct {
	// Code is the reason's code, sent as a string or a number.
	Code json.RawMessage `json:"code"`
}

// Reasons Last.fm ignores a scrobble for.
const (
	// IgnoredArtist means the artist is on Last.fm's ignore list.
	IgnoredArtist = 1
	// IgnoredTrack means the track is on Last.fm's ignore list.
	IgnoredTrack = 2
	// IgnoredTooOld means the play is older than Last.fm accepts.
	IgnoredTooOld = 3
	// IgnoredTooNew means the play is in the future.
	IgnoredTooNew = 4
	// IgnoredDailyLimit means the account reached its daily scrobble limit.
	IgnoredDailyLimit = 5
)

// MaxBatch is the most scrobbles one track.scrobble call takes.
const MaxBatch = 50

// NowPlaying tells Last.fm that a track started playing.
//
// Parameters:
//   - ctx: bounds the call.
//   - session: the session key.
//   - now: the track, whose At is left out.
//
// Returns:
//   - error: an [*APIError] matching [ErrSignIn], [ErrRejected] or [ErrUnavailable], or the
//     call failure.
func (c *Client) NowPlaying(ctx context.Context, session secrets.Secret, now *Scrobble) error {
	params := url.Values{"sk": {session.Reveal()}, "artist": {now.Artist}, "track": {now.Title}}

	if now.Album != "" {
		params.Set("album", now.Album)
	}

	if now.Length > 0 {
		params.Set("duration", strconv.FormatInt(int64(now.Length/time.Second), 10))
	}

	return c.call(ctx, "track.updateNowPlaying", params, nil)
}

// Scrobble records plays that count, up to [MaxBatch] in one call.
//
// Parameters:
//   - ctx: bounds the call.
//   - session: the session key.
//   - plays: the plays, from 1 to [MaxBatch].
//
// Returns:
//   - []int: for each play, in order, why Last.fm ignored it, such as [IgnoredTooOld], or 0 for
//     accepted.
//   - error: an [*APIError] matching [ErrSignIn], [ErrRejected] or [ErrUnavailable], or the
//     call failure.
func (c *Client) Scrobble(ctx context.Context, session secrets.Secret, plays []Scrobble) ([]int, error) {
	params := url.Values{"sk": {session.Reveal()}}

	for i := range plays {
		at := "[" + strconv.Itoa(i) + "]"

		params.Set("artist"+at, plays[i].Artist)
		params.Set("track"+at, plays[i].Title)
		params.Set("timestamp"+at, strconv.FormatInt(plays[i].At.Unix(), 10))
		params.Set("chosenByUser"+at, "1")

		if plays[i].Album != "" {
			params.Set("album"+at, plays[i].Album)
		}

		if plays[i].Length > 0 {
			params.Set("duration"+at, strconv.FormatInt(int64(plays[i].Length/time.Second), 10))
		}
	}

	var result scrobbleResult

	err := c.call(ctx, "track.scrobble", params, &result)
	if err != nil {
		return nil, err
	}

	return result.ignored(len(plays))
}

// ignored reads why each scrobble was ignored.
//
// Parameters:
//   - want: how many scrobbles the call sent.
//
// Returns:
//   - []int: each scrobble's ignored code, in order.
//   - error: [ErrBadResponse] when the answer does not hold one outcome per scrobble.
func (r *scrobbleResult) ignored(want int) ([]int, error) {
	var outcomes []outcome

	raw := r.Scrobbles.Scrobble
	if strings.HasPrefix(strings.TrimSpace(string(raw)), "{") {
		raw = append(append([]byte{'['}, raw...), ']')
	}

	err := json.Unmarshal(raw, &outcomes)
	if err != nil || len(outcomes) != want {
		return nil, fmt.Errorf("track.scrobble: %w", ErrBadResponse)
	}

	codes := make([]int, 0, want)

	for i := range outcomes {
		code, convErr := strconv.Atoi(strings.Trim(string(outcomes[i].IgnoredMessage.Code), `"`))
		if convErr != nil {
			return nil, fmt.Errorf("track.scrobble: %w", ErrBadResponse)
		}

		codes = append(codes, code)
	}

	return codes, nil
}
