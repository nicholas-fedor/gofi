// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
)

// TestThousands covers numbers short of a separator, a separator between each group of three
// digits, and a negative number.
func TestThousands(t *testing.T) {
	t.Parallel()

	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 1046: "1,046", 1234567: "1,234,567", -1234: "-1,234"} {
		assert.Equal(t, want, Thousands(n), "%d", n)
	}
}

// TestCount covers the noun for one, the noun for any other count, and a separated count.
func TestCount(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "1 track", Count(1, "track", "tracks"))
	assert.Equal(t, "0 tracks", Count(0, "track", "tracks"))
	assert.Equal(t, "1,046 entries", Count(1046, "entry", "entries"))
}

// TestPlural covers the singular noun for one, the noun with an s for any other count, and the
// thousands separators.
func TestPlural(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "1 result", Plural(1, "result"))
	assert.Equal(t, "0 results", Plural(0, "result"))
	assert.Equal(t, "1,284 results", Plural(1284, "result"))
}

// TestJoin covers the known details joined with the separator, and the unknown ones left out.
func TestJoin(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Boards of Canada · 1998", Join("Boards of Canada", "1998"))
	assert.Equal(t, "1998", Join("", "1998"))
	assert.Equal(t, "Air", Join("Air", ""))
	assert.Empty(t, Join())
}

// TestNoun covers the singular noun for one and the noun with an s for any other count.
func TestNoun(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "source", Noun(1, "source"))
	assert.Equal(t, "sources", Noun(0, "source"))
	assert.Equal(t, "sources", Noun(3, "source"))
}

// TestClock covers minutes and seconds, hours from one hour, seconds cut rather than rounded,
// and a negative length reading as zero.
func TestClock(t *testing.T) {
	t.Parallel()

	tests := map[time.Duration]string{
		0:                                      "0:00",
		4*time.Minute + 5*time.Second:          "4:05",
		59*time.Minute + 1999*time.Millisecond: "59:01",
		time.Hour + 2*time.Minute + 3*time.Second: "1:02:03",
		-time.Second: "0:00",
	}

	for length, want := range tests {
		assert.Equal(t, want, Clock(length), "%v", length)
	}
}

// TestParseClock covers the lengths [Clock] writes, and the texts that are none, such as a number without
// a colon, a part over 59, and a length no Duration fits.
func TestParseClock(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]time.Duration{
		"0:00": 0, "4:05": 4*time.Minute + 5*time.Second, "1:02:03": time.Hour + 2*time.Minute + 3*time.Second,
		"90:00": 90 * time.Minute, "10:00:03": 10*time.Hour + 3*time.Second,
	} {
		length, ok := ParseClock(text)
		assert.True(t, ok, text)
		assert.Equal(t, want, length, text)
	}

	for _, text := range []string{"", "90", "4:60", "1:60:00", "1:2:3:4", "-4:05", "4:", ":05", "LIVE", "4294967295:00:00"} {
		length, ok := ParseClock(text)
		assert.False(t, ok, text)
		assert.Zero(t, length, text)
	}
}

// TestMinutes covers a length to the nearest minute, in hours and minutes. The lengths are over an
// hour, under an hour, on the hour, under a minute, and unknown.
func TestMinutes(t *testing.T) {
	t.Parallel()

	for length, want := range map[time.Duration]string{
		27*time.Hour + 48*time.Minute + 10*time.Second: "27 h 48 min", 48*time.Minute + 20*time.Second: "48 min",
		3*time.Hour + 10*time.Second: "3 h", 20 * time.Second: "1 min", 0: "",
	} {
		assert.Equal(t, want, Minutes(length), length.String())
	}
}

// TestAlbumLength covers an album's length in total minutes, past an hour too, and seconds.
func TestAlbumLength(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "63:23", AlbumLength(63*time.Minute+23*time.Second))
	assert.Equal(t, "0:05", AlbumLength(5*time.Second))
}

// TestCountdown covers a time past an hour shown in minutes, a fraction of a second cut, and time
// already gone.
func TestCountdown(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "30:00", Countdown(30*time.Minute))
	assert.Equal(t, "90:00", Countdown(90*time.Minute))
	assert.Equal(t, "4:05", Countdown(4*time.Minute+5900*time.Millisecond))
	assert.Equal(t, "0:00", Countdown(-time.Second))
}

// TestYear covers a year, and nothing for an unknown year or one from a broken tag.
func TestYear(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "1998", Year(1998))
	assert.Empty(t, Year(0), "an unknown year shows nothing")
	assert.Empty(t, Year(1), "a broken tag shows nothing")
}

// TestLength covers a track's length, and nothing for an unknown one.
func TestLength(t *testing.T) {
	t.Parallel()

	assert.Empty(t, Length(0))
	assert.Equal(t, "2:31", Length(2*time.Minute+31*time.Second))
	assert.Equal(t, "1:02:03", Length(time.Hour+2*time.Minute+3*time.Second))
}

// TestListLength covers the lengths the command line's lists show, under and over an hour, and an
// unknown one as -.
func TestListLength(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "-", ListLength(0))
	assert.Equal(t, "-", ListLength(-time.Second))
	assert.Equal(t, "0:09", ListLength(9*time.Second))
	assert.Equal(t, "3:05", ListLength(3*time.Minute+5*time.Second))
	assert.Equal(t, "1:02:03", ListLength(time.Hour+2*time.Minute+3*time.Second))
}

// TestDecibels covers a gain written to one decimal place with the board's minus sign, a plus
// sign above zero, and no sign for a gain that rounds to zero.
func TestDecibels(t *testing.T) {
	t.Parallel()

	// tests lists each gain with the text it reads.
	tests := []struct {
		name string
		want string
		db   float64
	}{
		{name: "below zero", db: -7.1, want: "−7.1 dB"},
		{name: "rounded", db: -12.06, want: "−12.1 dB"},
		{name: "above zero", db: 3.25, want: "+3.3 dB"},
		{name: "just above zero", db: 0.04, want: "0.0 dB"},
		{name: "just below zero", db: -0.04, want: "0.0 dB"},
		{name: "zero", db: 0, want: "0.0 dB"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, Decibels(tt.db))
		})
	}
}

// TestHomePath covers folders in the home directory gaining a tilde. Other folders stay as they
// are, and so do folders that only start with the home directory's name.
func TestHomePath(t *testing.T) {
	t.Parallel()

	// tests lists each path with how the TUI shows it.
	tests := []struct {
		// path is the folder.
		path string
		// want is how the TUI shows it.
		want string
	}{
		{path: xdg.Home, want: "~"},
		{path: filepath.Join(xdg.Home, "Music", "Jazz"), want: filepath.FromSlash("~/Music/Jazz")},
		{path: xdg.Home + "-music", want: xdg.Home + "-music"},
		{path: "/mnt/nas/music", want: "/mnt/nas/music"},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, HomePath(tt.path))
		})
	}
}

// TestTracks covers a track count with its noun, even an empty count, which a playlist's delete
// dialog names.
func TestTracks(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "0 tracks", Tracks(0))
	assert.Equal(t, "1 track", Tracks(1))
	assert.Equal(t, "1,287 tracks", Tracks(1287))
}
