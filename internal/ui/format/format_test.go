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

// TestCountdown covers minutes past an hour staying minutes, seconds cut, and time gone.
func TestCountdown(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "30:00", Countdown(30*time.Minute))
	assert.Equal(t, "90:00", Countdown(90*time.Minute))
	assert.Equal(t, "4:05", Countdown(4*time.Minute+5900*time.Millisecond))
	assert.Equal(t, "0:00", Countdown(-time.Second))
}
