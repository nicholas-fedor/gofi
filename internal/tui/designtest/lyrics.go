// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// boardLyric is one line of the lyrics board's lyrics, with when it is sung and its words.
type boardLyric struct {
	// text is the line's words, or "" for a break between verses.
	text string
	// at is when the line is sung.
	at time.Duration
}

// BoardLyrics returns the synced lyrics the lyrics board shows. They are written for the boards and
// belong to no recording. At the boards' position of 2:07, the lines sung are Hold still and the
// night is listening.
//
// Returns:
//   - catalog.Lyrics: the lyrics.
//
//nolint:mnd // The times are the board's data.
func BoardLyrics() catalog.Lyrics {
	sung := []boardLyric{
		{at: MinSec(0, 18), text: "Under the pale lamp of the station"},
		{at: MinSec(0, 26), text: "I count the trains that never come"},
		{at: MinSec(0, 35), text: "Your voice is a coat I left behind"},
		{at: MinSec(0, 43), text: "Hung on a door in another town"},
		{at: MinSec(0, 52), text: ""},
		{at: MinSec(0, 56), text: "Slow, slow, the river keeps its name"},
		{at: MinSec(1, 4), text: "Even when the water changes"},
		{at: MinSec(1, 13), text: "Slow, slow, I keep the light on"},
		{at: MinSec(1, 21), text: "For a room that nobody enters"},
		{at: MinSec(1, 30), text: ""},
		{at: MinSec(1, 34), text: "Paper birds along the window"},
		{at: MinSec(1, 42), text: "Fold themselves back into letters"},
		{at: MinSec(1, 51), text: "Every word I meant to send you"},
		{at: MinSec(1, 59), text: "Waiting for a softer weather"},
		{at: MinSec(2, 5), text: "Hold still, the night is listening"},
		{at: MinSec(2, 13), text: "Hold still, it knows the words by heart"},
		{at: MinSec(2, 22), text: "Hold still and let the morning find us"},
		{at: MinSec(2, 30), text: "Somewhere between the end and the start"},
		{at: MinSec(2, 39), text: ""},
		{at: MinSec(2, 43), text: "Under the pale lamp of the station"},
		{at: MinSec(2, 51), text: "I count the trains that never come"},
		{at: MinSec(3, 0), text: "And one by one the windows darken"},
		{at: MinSec(3, 8), text: "And one by one they all go home"},
		{at: MinSec(3, 17), text: ""},
		{at: MinSec(3, 21), text: "Slow, slow, the river keeps its name"},
		{at: MinSec(3, 29), text: "Even when the water changes"},
		{at: MinSec(3, 38), text: "Slow, slow, I keep the light on"},
		{at: MinSec(3, 46), text: "For a room that nobody enters"},
		{at: MinSec(3, 55), text: ""},
		{at: MinSec(3, 59), text: "Hold still, the night is listening"},
		{at: MinSec(4, 7), text: "Hold still, it knows the words by heart"},
		{at: MinSec(4, 16), text: "Hold still and let the morning find us"},
		{at: MinSec(4, 24), text: "Somewhere between the end and the start"},
	}

	lines := make([]catalog.LyricLine, 0, len(sung))

	for _, line := range sung {
		lines = append(lines, catalog.LyricLine{Text: line.text, Start: line.at})
	}

	return catalog.Lyrics{Lines: lines, Synced: true}
}
