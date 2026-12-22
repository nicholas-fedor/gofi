// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// line returns a lyric line sung at a time in milliseconds.
//
// Parameters:
//   - text: the line's text.
//   - millis: when it is sung, in milliseconds.
//
// Returns:
//   - LyricLine: the line.
func line(text string, millis int) LyricLine {
	return LyricLine{Text: text, Start: time.Duration(millis) * time.Millisecond}
}

// plainLines returns the lines of lyrics that are not synced.
//
// Parameters:
//   - texts: the text of each line.
//
// Returns:
//   - []LyricLine: the lines.
func plainLines(texts ...string) []LyricLine {
	lines := make([]LyricLine, 0, len(texts))

	for _, text := range texts {
		lines = append(lines, LyricLine{Text: text, Start: 0})
	}

	return lines
}

// TestParseLyricsSynced covers LRC text with time stamps:
//   - fractions of one to three digits or none, and a colon before the fraction.
//   - several stamps on a line, lines out of order, and a stamp without words.
//   - the offset tag either way, and enhanced word stamps.
//   - the tags, plain lines, carriage returns, and byte order mark around them.
func TestParseLyricsSynced(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		text string
		want []LyricLine
	}{
		{
			name: "fractions",
			text: "[00:01.5]a\n[00:02.25]b\n[00:03.125]c\n[00:04]d\n[00:05:50]e\n[1:06.1234]f",
			want: []LyricLine{
				line("a", 1500), line("b", 2250), line("c", 3125), line("d", 4000), line("e", 5500),
				line("f", 66123),
			},
		},
		{
			name: "several stamps and order",
			text: "[00:10.00]chorus\n[00:05.00] [00:20.00]Again   and  again \n[00:15.00]",
			want: []LyricLine{
				line("Again and again", 5000), line("chorus", 10000), line("", 15000),
				line("Again and again", 20000),
			},
		},
		{
			name: "tags and stray lines",
			text: "\ufeff[ar:Portishead]\r\n[ti:Roads]\r\nstray\r[00:01.00]Oh, can't anybody see\r\n[length: 5:05]",
			want: []LyricLine{line("Oh, can't anybody see", 1000)},
		},
		{
			name: "positive offset",
			text: "[offset:+500]\n[00:01.00]one\n[00:00.20]zero",
			want: []LyricLine{line("zero", 0), line("one", 500)},
		},
		{
			name: "negative offset",
			text: "[00:01.00]one\n[offset: -250]",
			want: []LyricLine{line("one", 1250)},
		},
		{
			name: "offset that states none",
			text: "[offset:soon]\n[offset:99999999999]\n[00:01.00]one",
			want: []LyricLine{line("one", 1000)},
		},
		{
			name: "word stamps",
			text: "[00:01.00]<00:01.00> Hello <00:01.50>world <tag> <00:02.00",
			want: []LyricLine{line("Hello world <tag> <00:02.00", 1000)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := ParseLyrics(tt.text)
			assert.True(t, got.Synced)
			assert.Equal(t, tt.want, got.Lines)
		})
	}
}

// TestParseLyricsPlain covers text without time stamps:
//   - lines keep their order and their inner blank lines.
//   - the blank lines at either end are dropped, and tags are left out.
//   - brackets that are no tag or no stamp stay as words.
func TestParseLyricsPlain(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		text string
		want []LyricLine
	}{
		{
			name: "verses",
			text: "\n\n  Let us have peace\nLet us have life  \n\nLet us escape\n\n",
			want: plainLines("Let us have peace", "Let us have life", "", "Let us escape"),
		},
		{
			name: "tags and sections",
			text: "[ar:Metallica]\n[Chorus]\n[Chorus: Hetfield]\nThe blitzkrieg\n[al]",
			want: plainLines("[Chorus]", "[Chorus: Hetfield]", "The blitzkrieg", "[al]"),
		},
		{
			name: "brackets that are no stamp",
			text: "[1:60.00]too many seconds\n[123456:00]too many minutes\n[00:01.]no fraction\n[00:01.x]bad\n" +
				"[:01]no minutes\n[00:01.00 unclosed",
			want: plainLines("[1:60.00]too many seconds", "[123456:00]too many minutes", "[00:01.]no fraction",
				"[00:01.x]bad", "[:01]no minutes", "[00:01.00 unclosed"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := ParseLyrics(tt.text)
			assert.False(t, got.Synced)
			assert.Equal(t, tt.want, got.Lines)
		})
	}
}

// TestParseLyricsEmpty covers text without words, which gives the zero lyrics.
func TestParseLyricsEmpty(t *testing.T) {
	t.Parallel()

	for _, text := range []string{"", "\n \n\t\n", "[ar:Nobody]\n[ti:Silence]", "\ufeff"} {
		assert.Equal(t, Lyrics{Lines: nil, Synced: false}, ParseLyrics(text), "%q", text)
	}
}
