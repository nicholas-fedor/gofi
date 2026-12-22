// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// syncedVerse returns synced lyrics of three lines, sung at 1, 3, and 3 seconds, the last two at
// once.
//
// Returns:
//   - Lyrics: the lyrics.
func syncedVerse() Lyrics {
	return Lyrics{Lines: []LyricLine{
		{Text: "Did you realize", Start: time.Second},
		{Text: "No one can see", Start: 3 * time.Second},
		{Text: "Inside your view", Start: 3 * time.Second},
	}, Synced: true}
}

// TestLyricsLineAt covers finding the line sung at a position. None is before the first line, and
// the last line is past the end. Of lines that start together, the last one is sung. Lyrics that
// are not synced have no such line.
func TestLyricsLineAt(t *testing.T) {
	t.Parallel()

	verse := syncedVerse()

	tests := []struct {
		name     string
		lyrics   Lyrics
		position time.Duration
		want     int
	}{
		{name: "before the first line", lyrics: verse, position: 999 * time.Millisecond, want: -1},
		{name: "at the first line", lyrics: verse, position: time.Second, want: 0},
		{name: "between lines", lyrics: verse, position: 2 * time.Second, want: 0},
		{name: "lines that start together", lyrics: verse, position: 3 * time.Second, want: 2},
		{name: "past the end", lyrics: verse, position: time.Hour, want: 2},
		{name: "no lines", lyrics: Lyrics{Lines: nil, Synced: true}, position: time.Second, want: -1},
		{
			name: "not synced", position: time.Hour, want: -1,
			lyrics: Lyrics{Lines: []LyricLine{{Text: "words", Start: 0}}, Synced: false},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.lyrics.LineAt(tt.position))
		})
	}
}

// TestLyricsShifted covers moving synced lines earlier and later. A line moved before the start
// starts at 0. The original lines are not changed, and lyrics that are not synced are not moved.
func TestLyricsShifted(t *testing.T) {
	t.Parallel()

	verse := syncedVerse()

	earlier := verse.Shifted(2 * time.Second)
	assert.Equal(t, []LyricLine{
		{Text: "Did you realize", Start: 0},
		{Text: "No one can see", Start: time.Second},
		{Text: "Inside your view", Start: time.Second},
	}, earlier.Lines)
	assert.True(t, earlier.Synced)
	assert.Equal(t, time.Second, verse.Lines[0].Start, "the original lines stay as they were")

	later := verse.Shifted(-500 * time.Millisecond)
	assert.Equal(t, 1500*time.Millisecond, later.Lines[0].Start)

	assert.Equal(t, verse, verse.Shifted(0))

	plain := Lyrics{Lines: []LyricLine{{Text: "words", Start: 0}}, Synced: false}
	assert.Equal(t, plain, plain.Shifted(time.Second))
}
