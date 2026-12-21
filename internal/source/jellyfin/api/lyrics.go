// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"net/url"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// Lyrics are an item's lyrics as the server keeps them, its LyricDto.
//
//nolint:tagliatelle // The Jellyfin wire format uses PascalCase.
type Lyrics struct {
	// Metadata describes the lyrics.
	Metadata LyricMetadata `json:"Metadata"`
	// Lyrics lists the lines in the order they are sung.
	Lyrics []LyricLine `json:"Lyrics"`
}

// LyricMetadata describes an item's lyrics. Each field is nil when the server does not say.
//
//nolint:tagliatelle // The Jellyfin wire format uses PascalCase.
type LyricMetadata struct {
	// Offset is the lyrics' offset against the audio in ticks of 100 nanoseconds.
	Offset *int64 `json:"Offset"`
	// IsSynced reports whether each line's Start says when it is sung.
	IsSynced *bool `json:"IsSynced"`
}

// LyricLine is one line of an item's lyrics.
//
//nolint:tagliatelle // The Jellyfin wire format uses PascalCase.
type LyricLine struct {
	// Start is how far into the item the line is sung in ticks of 100 nanoseconds, or nil when the
	// lyrics are not synced.
	Start *int64 `json:"Start"`
	// Text is the line's words.
	Text string `json:"Text"`
}

// Lyrics returns the lyrics of the item with itemID.
//
// Parameters:
//   - ctx: bounds the request.
//   - itemID: the item ID.
//
// Returns:
//   - Lyrics: the item's lyrics.
//   - error: a refusal of the credentials, [ErrNotFound] for an item the server does not have or
//     an item without lyrics, a failure for an answer that is not Jellyfin's, or the redacted
//     transport failure.
func (c *Client) Lyrics(ctx context.Context, itemID string) (Lyrics, error) {
	var lyrics Lyrics

	err := c.getJSON(ctx, "/Audio/"+url.PathEscape(itemID)+"/Lyrics", nil, &lyrics)
	if err != nil {
		return Lyrics{}, err
	}

	return lyrics, nil
}

// Shift returns how much earlier every line is sung than its Start says.
//
// Returns:
//   - [time.Duration]: the offset, or 0 when the server does not say.
func (m LyricMetadata) Shift() time.Duration {
	if m.Offset == nil {
		return 0
	}

	return time.Duration(*m.Offset) * tick
}

// At returns how far into the item the line is sung.
//
// Returns:
//   - [time.Duration]: the time, or 0 when it is negative or too long for a duration.
//   - bool: whether the line says when it is sung.
func (l LyricLine) At() (time.Duration, bool) {
	if l.Start == nil {
		return 0, false
	}

	at, ok := audio.FrameTime(*l.Start, ticksPerSecond)
	if !ok {
		return 0, true
	}

	return at, true
}
