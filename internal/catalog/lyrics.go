// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"slices"
	"time"
)

// Lyrics are the words of a track, line by line, as its source keeps them. Synced lyrics say
// when each line is sung.
type Lyrics struct {
	// Lines are the lines in the order they are sung, or nil for a track without lyrics. Synced
	// lyrics hold them in time order.
	Lines []LyricLine
	// Synced reports whether each line's Start says when it is sung.
	Synced bool
}

// LyricLine is one line of a track's lyrics.
type LyricLine struct {
	// Text is the line's words, or "" for a break, such as between verses.
	Text string
	// Start is how far into the track the line is sung, or 0 for lyrics that are not synced.
	Start time.Duration
}

// LineAt returns the line sung at a position in the track.
//
// Parameters:
//   - position: how far the track has played.
//
// Returns:
//   - int: the index in Lines of the last line that starts at or before position, or -1 before
//     the first line and for lyrics that are not synced.
func (l Lyrics) LineAt(position time.Duration) int {
	if !l.Synced {
		return -1
	}

	// Since the comparison never reports a match, the search returns the first line that starts
	// after the position, which follows the line sung.
	next, _ := slices.BinarySearchFunc(l.Lines, position, func(line LyricLine, at time.Duration) int {
		if line.Start <= at {
			return -1
		}

		return 1
	})

	return next - 1
}

// Shifted returns the lyrics with every line sung earlier by offset, or later for a negative
// offset, as the offsets of LRC files and OpenSubsonic servers move them. No line starts before
// the track does.
//
// Parameters:
//   - offset: how much earlier each line is sung.
//
// Returns:
//   - Lyrics: the shifted lyrics, in new lines. Lyrics that are not synced come back as they are.
func (l Lyrics) Shifted(offset time.Duration) Lyrics {
	if !l.Synced || offset == 0 {
		return l
	}

	lines := make([]LyricLine, 0, len(l.Lines))

	for _, line := range l.Lines {
		lines = append(lines, LyricLine{Text: line.Text, Start: max(line.Start-offset, 0)})
	}

	return Lyrics{Lines: lines, Synced: true}
}
