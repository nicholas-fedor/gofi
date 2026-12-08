// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Limits on the values an LRC text may state.
const (
	// lrcMinuteDigits is the most digits the minutes of a time stamp may have, which keeps every
	// stamp far from overflowing a duration.
	lrcMinuteDigits = 5
	// lrcSecondDigits is the most digits the seconds of a time stamp may have.
	lrcSecondDigits = 2
	// lrcFractionDigits is how many digits of a stamp's fraction of a second count. Further
	// digits are dropped.
	lrcFractionDigits = 3
	// lrcMaxOffset is the largest offset tag that counts, in milliseconds either way. A larger
	// one is no real offset.
	lrcMaxOffset = int(24 * time.Hour / time.Millisecond)
)

// ParseLyrics reads lyrics from text in the LRC format, or from plain text.
//
// A line that starts with one or more time stamps, such as [01:02.50], is sung at each of them.
// A stamp counts minutes and seconds, with an optional fraction of a second after a dot or a
// colon. The word stamps of enhanced LRC, such as <01:02.50>, are dropped from the words. The
// offset tag moves every line, earlier for a positive number of milliseconds, and the other tags,
// such as [ar:Portishead], are left out. Text without a time stamp is plain lyrics, kept line by
// line without the tags and the blank lines at either end. A line in brackets that is no tag,
// such as [Chorus], stays.
//
// Parameters:
//   - text: the lyrics, as an LRC file or a tag holds them.
//
// Returns:
//   - Lyrics: the lyrics, synced in time order when any line has a time stamp, or the zero Lyrics
//     for text without words.
func ParseLyrics(text string) Lyrics {
	text = strings.TrimPrefix(text, "\ufeff")
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")

	var (
		synced []LyricLine
		plain  []string
		offset time.Duration
	)

	for raw := range strings.SplitSeq(text, "\n") {
		line := strings.TrimSpace(raw)

		stamps, words := lrcStamps(line)
		if len(stamps) > 0 {
			words = lrcWords(words)

			for _, at := range stamps {
				synced = append(synced, LyricLine{Text: words, Start: at})
			}

			continue
		}

		if key, value, ok := lrcTag(line); ok {
			if key == "offset" {
				offset = lrcOffset(value, offset)
			}

			continue
		}

		plain = append(plain, line)
	}

	if len(synced) > 0 {
		slices.SortStableFunc(synced, func(a, b LyricLine) int { return cmp.Compare(a.Start, b.Start) })

		return Lyrics{Lines: synced, Synced: true}.Shifted(offset)
	}

	return plainLyrics(plain)
}

// plainLyrics returns lyrics that are not synced from their lines, without the blank lines at
// either end.
//
// Parameters:
//   - plain: the lines, each trimmed.
//
// Returns:
//   - Lyrics: the lyrics, or the zero Lyrics when no line has words.
func plainLyrics(plain []string) Lyrics {
	first := slices.IndexFunc(plain, func(line string) bool { return line != "" })
	if first < 0 {
		return Lyrics{Lines: nil, Synced: false}
	}

	last := len(plain) - 1
	for plain[last] == "" {
		last--
	}

	lines := make([]LyricLine, 0, last-first+1)

	for _, line := range plain[first : last+1] {
		lines = append(lines, LyricLine{Text: line, Start: 0})
	}

	return Lyrics{Lines: lines, Synced: false}
}

// lrcStamps reads the time stamps at the start of a line.
//
// Parameters:
//   - line: the line, trimmed.
//
// Returns:
//   - []time.Duration: the stamps, in the line's order, or nil for a line that starts with none.
//   - string: the rest of the line after the stamps, or the whole line when it has none.
func lrcStamps(line string) ([]time.Duration, string) {
	var stamps []time.Duration

	rest := line

	for strings.HasPrefix(rest, "[") {
		end := strings.IndexByte(rest, ']')
		if end < 0 {
			break
		}

		at, ok := lrcTime(rest[1:end])
		if !ok {
			break
		}

		stamps = append(stamps, at)
		rest = strings.TrimLeftFunc(rest[end+1:], unicode.IsSpace)
	}

	if len(stamps) == 0 {
		return nil, line
	}

	return stamps, rest
}

// lrcTime reads one time stamp, such as 01:02.50, 1:02, 01:02:50 or 01:02.503.
//
// Parameters:
//   - stamp: the stamp, without its brackets.
//
// Returns:
//   - [time.Duration]: the time the stamp names.
//   - bool: whether stamp is a time stamp.
func lrcTime(stamp string) (time.Duration, bool) {
	minutes, seconds, ok := strings.Cut(stamp, ":")
	if !ok {
		return 0, false
	}

	fraction := ""

	if at := strings.IndexAny(seconds, ".:"); at >= 0 {
		seconds, fraction = seconds[:at], seconds[at+1:]
		if fraction == "" {
			return 0, false
		}
	}

	whole, okMinutes := lrcNumber(minutes, lrcMinuteDigits)
	secs, okSeconds := lrcNumber(seconds, lrcSecondDigits)

	if !okMinutes || !okSeconds || secs >= int(time.Minute/time.Second) {
		return 0, false
	}

	millis := 0

	if fraction != "" {
		// A fraction of 5 is half a second, so it is read as the digits of 500 milliseconds.
		digits := (fraction + "000")[:lrcFractionDigits]

		value, okFraction := lrcNumber(digits, lrcFractionDigits)
		if !okFraction || !allDigits(fraction) {
			return 0, false
		}

		millis = value
	}

	return time.Duration(whole)*time.Minute + time.Duration(secs)*time.Second +
		time.Duration(millis)*time.Millisecond, true
}

// lrcNumber reads a number that has no more digits than a limit.
//
// Parameters:
//   - digits: the number's text.
//   - limit: the most digits it may have.
//
// Returns:
//   - int: the number.
//   - bool: whether digits holds 1 to limit ASCII digits and nothing else.
func lrcNumber(digits string, limit int) (int, bool) {
	if digits == "" || len(digits) > limit || !allDigits(digits) {
		return 0, false
	}

	number, err := strconv.Atoi(digits)

	return number, err == nil
}

// allDigits reports whether text holds ASCII digits alone.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - bool: whether every byte is a digit, true for "".
func allDigits(text string) bool {
	return !strings.ContainsFunc(text, func(r rune) bool { return r < '0' || r > '9' })
}

// lrcTag reads a line that is one of the tags of an LRC file, such as [ar:Portishead].
//
// Parameters:
//   - line: the line, trimmed.
//
// Returns:
//   - key: the tag's name, in lower case.
//   - value: the tag's value.
//   - ok: whether the line is a tag. A line in brackets with another name is no tag.
//
//nolint:nonamedreturns // Same-type returns need names.
func lrcTag(line string) (key, value string, ok bool) {
	inner, ok := strings.CutPrefix(line, "[")
	if !ok {
		return "", "", false
	}

	inner, ok = strings.CutSuffix(inner, "]")
	if !ok {
		return "", "", false
	}

	key, value, ok = strings.Cut(inner, ":")

	key = strings.ToLower(strings.TrimSpace(key))

	switch key {
	case "ar", "al", "ti", "au", "lr", "length", "by", "offset", "re", "tool", "ve", "la", "id":
		return key, strings.TrimSpace(value), ok
	default:
		return "", "", false
	}
}

// lrcOffset reads the value of an offset tag.
//
// Parameters:
//   - value: the tag's value, a signed number of milliseconds.
//   - current: the offset so far.
//
// Returns:
//   - [time.Duration]: the offset the value states, or current for a value that states none.
func lrcOffset(value string, current time.Duration) time.Duration {
	millis, err := strconv.Atoi(value)
	if err != nil || millis < -lrcMaxOffset || millis > lrcMaxOffset {
		return current
	}

	return time.Duration(millis) * time.Millisecond
}

// lrcWords returns the words of a synced line without the word stamps of enhanced LRC, and with
// each run of spaces as one space.
//
// Parameters:
//   - words: the line after its time stamps.
//
// Returns:
//   - string: the words.
func lrcWords(words string) string {
	var kept strings.Builder

	for {
		open := strings.IndexByte(words, '<')
		if open < 0 {
			break
		}

		end := strings.IndexByte(words[open:], '>')
		if end < 0 {
			break
		}

		kept.WriteString(words[:open])

		stamp := words[open : open+end+1]
		if _, ok := lrcTime(stamp[1 : len(stamp)-1]); !ok {
			kept.WriteString(stamp)
		}

		words = words[open+end+1:]
	}

	kept.WriteString(words)

	return strings.Join(strings.Fields(kept.String()), " ")
}
