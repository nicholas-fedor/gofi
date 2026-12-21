// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// StructuredLyrics is one set of a song's lyrics as an OpenSubsonic server keeps them, such as the
// lyrics in one language.
type StructuredLyrics struct {
	// Line lists the lines, in time order when the set is synced.
	Line []LyricLine `json:"line"`
	// Offset is how many milliseconds earlier every line is sung, or 0.
	Offset int64 `json:"offset"`
	// Synced reports whether each line's Start says when it is sung.
	Synced bool `json:"synced"`
}

// LyricLine is one line of a set of structured lyrics.
type LyricLine struct {
	// Value is the line's words.
	Value string `json:"value"`
	// Start is how many milliseconds into the song the line is sung, or 0 in a set that is not
	// synced.
	Start int64 `json:"start"`
}

// lyricsList holds a getLyricsBySongId result.
type lyricsList struct {
	// StructuredLyrics lists the song's sets of lyrics.
	StructuredLyrics []StructuredLyrics `json:"structuredLyrics"`
}

// plainLyrics holds a getLyrics result.
type plainLyrics struct {
	// Value is the lyrics as plain text, or "" when the server found none.
	Value string `json:"value"`
}

// millisPerSecond converts the milliseconds of structured lyrics.
const millisPerSecond = 1000

// Lyrics returns a song's structured lyrics through getLyricsBySongId, which servers with the
// OpenSubsonic songLyrics extension answer. Only the main sets come, without word timings.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the song ID.
//
// Returns:
//   - []StructuredLyrics: the song's sets of lyrics, or none for a song without lyrics.
//   - error: [ErrNotFound] for a song the server does not have, an error for an answer without
//     the list, or the call failure.
func (c *Client) Lyrics(ctx context.Context, id string) ([]StructuredLyrics, error) {
	resp, err := c.call(ctx, "getLyricsBySongId", url.Values{"id": {id}})
	if err != nil {
		return nil, err
	}

	if resp.LyricsList == nil {
		return nil, fmt.Errorf("getLyricsBySongId: %w", errBadResponse)
	}

	return resp.LyricsList.StructuredLyrics, nil
}

// PlainLyrics returns the lyrics a server finds for a song by its artist and title, through
// getLyrics, which every Subsonic server answers.
//
// Parameters:
//   - ctx: bounds the call.
//   - artist: the song's artist.
//   - title: the song's title.
//
// Returns:
//   - string: the lyrics as plain text, or "" when the server finds none.
//   - error: the call failure.
func (c *Client) PlainLyrics(ctx context.Context, artist, title string) (string, error) {
	resp, err := c.call(ctx, "getLyrics", url.Values{"artist": {artist}, "title": {title}})
	if err != nil {
		return "", err
	}

	if resp.Lyrics == nil {
		return "", nil
	}

	return resp.Lyrics.Value, nil
}

// Shift returns how much earlier every line of the set is sung than its Start says.
//
// Returns:
//   - [time.Duration]: the offset, negative for lines sung later.
func (s *StructuredLyrics) Shift() time.Duration {
	return time.Duration(s.Offset) * time.Millisecond
}

// At returns how far into the song the line is sung.
//
// Returns:
//   - [time.Duration]: the time, or 0 when it is negative or too long for a duration.
func (l LyricLine) At() time.Duration {
	at, ok := audio.FrameTime(l.Start, millisPerSecond)
	if !ok {
		return 0
	}

	return at
}
