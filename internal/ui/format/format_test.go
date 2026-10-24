// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"testing"
	"time"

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

// TestAlbumLength covers an album's length in total minutes, past an hour too, and seconds.
func TestAlbumLength(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "63:23", AlbumLength(63*time.Minute+23*time.Second))
	assert.Equal(t, "0:05", AlbumLength(5*time.Second))
}

// TestCountdown covers minutes past an hour staying minutes, seconds cut, and time gone.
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

// TestListLength covers the lengths the command line's lists show, under and over an hour, and
// an unknown one as -.
func TestListLength(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "-", ListLength(0))
	assert.Equal(t, "-", ListLength(-time.Second))
	assert.Equal(t, "0:09", ListLength(9*time.Second))
	assert.Equal(t, "3:05", ListLength(3*time.Minute+5*time.Second))
	assert.Equal(t, "1:02:03", ListLength(time.Hour+2*time.Minute+3*time.Second))
}
