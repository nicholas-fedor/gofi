// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"fmt"
	"strconv"
	"time"
)

// digitGroup is how many digits a thousands separator sets apart.
const digitGroup = 3

// Thousands formats n with commas between groups of three digits, such as 1,046.
//
// Parameters:
//   - n: the number.
//
// Returns:
//   - string: the formatted number.
func Thousands(n int) string {
	if n < 0 {
		return "-" + Thousands(-n)
	}

	digits := strconv.Itoa(n)
	out := make([]byte, 0, len(digits)+len(digits)/digitGroup)

	for i := range len(digits) {
		if i > 0 && (len(digits)-i)%digitGroup == 0 {
			out = append(out, ',')
		}

		out = append(out, digits[i])
	}

	return string(out)
}

// Count returns a count, with thousands separators, and its noun.
//
// Parameters:
//   - n: the count.
//   - one: the noun for one.
//   - many: the noun for any other count.
//
// Returns:
//   - string: such as "1 track" or "1,046 tracks".
func Count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}

	return Thousands(n) + " " + many
}

// Plural returns a count, with thousands separators, and a noun that takes an s for any count
// but one.
//
// Parameters:
//   - n: the count.
//   - word: the noun for one.
//
// Returns:
//   - string: such as "1 result" or "1,284 results".
func Plural(n int, word string) string {
	return Thousands(n) + " " + Noun(n, word)
}

// Noun returns a noun for a count, with an s for any count but one.
//
// Parameters:
//   - n: the count.
//   - word: the noun for one.
//
// Returns:
//   - string: such as "source" or "sources".
func Noun(n int, word string) string {
	if n == 1 {
		return word
	}

	return word + "s"
}

// Clock formats a length as m:ss, or as h:mm:ss from one hour. A negative length reads as 0:00.
//
// Parameters:
//   - length: the length.
//
// Returns:
//   - string: such as 4:05 or 1:02:03.
func Clock(length time.Duration) string {
	length = max(length, 0)

	hours, minutes, seconds := length/time.Hour, length%time.Hour/time.Minute, length%time.Minute/time.Second

	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, seconds)
	}

	return fmt.Sprintf("%d:%02d", minutes, seconds)
}

// Countdown formats the time left as minutes and seconds, however many minutes there are, as a
// sign-in code's countdown shows it. Time already gone reads as 0:00.
//
// Parameters:
//   - left: the time left.
//
// Returns:
//   - string: such as 30:00 or 4:05.
func Countdown(left time.Duration) string {
	left = max(left, 0)

	return fmt.Sprintf("%d:%02d", left/time.Minute, left%time.Minute/time.Second)
}
