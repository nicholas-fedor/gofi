// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/adrg/xdg"
)

// Numbers the TUI and the command line write.
const (
	// digitGroup is how many digits a thousands separator sets apart.
	digitGroup = 3
	// firstYear is the earliest year shown, since earlier years come from broken tags.
	firstYear = 1000
)

// Gains in dB.
const (
	// Minus comes before a gain below zero, the minus sign U+2212.
	Minus = "−"
	// Plus comes before a gain above zero.
	Plus = "+"
	// DecibelUnit follows a gain.
	DecibelUnit = " dB"
	// decibelTenths is how many steps a dB of gain shows in, which is one decimal place.
	decibelTenths = 10
)

// The form of a length that [ParseClock] reads.
const (
	// clockParts is the most parts between colons, which are hours, minutes, and seconds.
	clockParts = 3
	// clockBase is the seconds in a minute and the minutes in an hour.
	clockBase = 60
)

// trackNoun counts tracks, as in 18 tracks.
const trackNoun = "track"

// Units of [Minutes].
const (
	// minutesPerHour is the minutes in an hour.
	minutesPerHour = 60
	// minutesUnit follows a count of minutes.
	minutesUnit = " min"
	// hoursUnit follows a count of hours.
	hoursUnit = " h"
)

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

// Count returns a count with thousands separators and its noun.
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

// Plural returns a count with thousands separators, and a noun that takes an s for any count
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

// Join joins the details that are known with [Separator].
//
// Parameters:
//   - details: the details, each "" when unknown.
//
// Returns:
//   - string: the known details joined, or "" when none is known.
func Join(details ...string) string {
	known := make([]string, 0, len(details))

	for _, detail := range details {
		if detail != "" {
			known = append(known, detail)
		}
	}

	return strings.Join(known, Separator)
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

// Clock formats a length as m:ss, or as h:mm:ss from one hour, or 0:00 when it is negative.
//
// Parameters:
//   - length: the length.
//
// Returns:
//   - string: the length, such as 4:05, or 1:02:03.
func Clock(length time.Duration) string {
	length = max(length, 0)

	hours, minutes, seconds := length/time.Hour, length%time.Hour/time.Minute, length%time.Minute/time.Second

	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, seconds)
	}

	return fmt.Sprintf("%d:%02d", minutes, seconds)
}

// ParseClock reads a length written as m:ss or h:mm:ss.
//
// Parameters:
//   - text: the length, such as 4:05 or 1:02:03.
//
// Returns:
//   - [time.Duration]: the length, or 0 when text is none.
//   - bool: whether text is a length that fits a Duration, about 292 years.
func ParseClock(text string) (time.Duration, bool) {
	parts := strings.Split(text, ":")
	if len(parts) == 1 || len(parts) > clockParts {
		return 0, false
	}

	// Each part fits 32 bits, so the seconds of three fit 64 bits without wrapping.
	var total uint64

	for i, part := range parts {
		value, err := strconv.ParseUint(part, 10, 32)
		if err != nil || (i > 0 && value >= clockBase) {
			return 0, false
		}

		total = total*clockBase + value
	}

	if total > uint64(math.MaxInt64/time.Second) {
		return 0, false
	}

	return time.Duration(total) * time.Second, true
}

// Length formats a track's length, or nothing when it is unknown.
//
// Parameters:
//   - length: the length, or 0 when unknown.
//
// Returns:
//   - string: the formatted length, such as "2:31", or "".
func Length(length time.Duration) string {
	if length <= 0 {
		return ""
	}

	return Clock(length)
}

// ListLength formats a length as the command line's lists show it, or - when it is unknown.
//
// Parameters:
//   - length: the length, or 0 or less when unknown.
//
// Returns:
//   - string: the length as [Clock] shows it, such as 4:05, or -.
func ListLength(length time.Duration) string {
	if length <= 0 {
		return "-"
	}

	return Clock(length)
}

// Minutes formats a length to the nearest minute, at least one, in hours and minutes, such as a
// playlist's length or the time a sleep timer has left.
//
// Parameters:
//   - length: the length, or 0 or less when unknown.
//
// Returns:
//   - string: such as 27 h 48 min, 3 h, or 48 min, or "" when the length is unknown.
func Minutes(length time.Duration) string {
	if length <= 0 {
		return ""
	}

	total := max(int(length.Round(time.Minute)/time.Minute), 1)
	hours, minutes := total/minutesPerHour, total%minutesPerHour

	switch {
	case hours == 0:
		return strconv.Itoa(minutes) + minutesUnit
	case minutes == 0:
		return strconv.Itoa(hours) + hoursUnit
	default:
		return strconv.Itoa(hours) + hoursUnit + " " + strconv.Itoa(minutes) + minutesUnit
	}
}

// AlbumLength formats an album's length as its total minutes and seconds, without hours. The album
// list and the album detail show it that way.
//
// Parameters:
//   - length: the length.
//
// Returns:
//   - string: such as 63:23 or 0:05.
func AlbumLength(length time.Duration) string {
	return fmt.Sprintf("%d:%02d", int(length/time.Minute), int(length%time.Minute/time.Second))
}

// Countdown formats the time left as its total minutes and seconds, without hours, as a sign-in
// code's countdown shows it. Time already gone reads as 0:00.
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

// Year formats a year, or nothing when it is unknown or comes from a broken tag.
//
// Parameters:
//   - year: the year, or 0.
//
// Returns:
//   - string: the year, or "".
func Year(year int) string {
	if year < firstYear {
		return ""
	}

	return strconv.Itoa(year)
}

// Decibels formats a gain to one decimal place with the minus sign the board writes, such as −7.1
// dB or +3.2 dB. A gain that rounds to zero reads 0.0 dB, with no sign.
//
// Parameters:
//   - db: the gain in dB.
//
// Returns:
//   - string: the gain.
func Decibels(db float64) string {
	tenths := math.Round(db * decibelTenths)
	text := strconv.FormatFloat(math.Abs(tenths)/decibelTenths, 'f', 1, 64) + DecibelUnit

	switch {
	case tenths < 0:
		return Minus + text
	case tenths > 0:
		return Plus + text
	default:
		return text
	}
}

// HomePath writes a path in the home directory with a tilde.
//
// Parameters:
//   - path: the absolute path.
//
// Returns:
//   - string: the path with the home directory replaced by ~, or the path as it is.
func HomePath(path string) string {
	home := xdg.Home

	switch {
	case home == "":
		return path
	case path == home:
		return "~"
	case strings.HasPrefix(path, home+string(filepath.Separator)):
		return "~" + path[len(home):]
	default:
		return path
	}
}

// Tracks counts tracks with their noun, such as 0 tracks, 1 track, or 1,287 tracks.
//
// Parameters:
//   - count: the number of tracks.
//
// Returns:
//   - string: the count with its noun.
func Tracks(count int) string {
	return Plural(count, trackNoun)
}
