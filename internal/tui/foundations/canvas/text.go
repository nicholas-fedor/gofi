// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// ellipsis marks truncated text.
const ellipsis = "…"

// Fit truncates s to width cells, ending with an ellipsis when it was cut.
//
// Parameters:
//   - s: the text.
//   - width: the most cells it may take.
//
// Returns:
//   - string: the text, or empty for a width of 0 or less.
func Fit(s string, width int) string {
	if width <= 0 {
		return ""
	}

	return ansi.Truncate(s, width, ellipsis)
}

// FitTail truncates text to its last width cells, starting with an ellipsis when it was cut. The
// end of the text stays in view.
//
// Parameters:
//   - text: the text to fit.
//   - width: the most cells the result may take.
//
// Returns:
//   - string: text when it fits, else its end behind an ellipsis, or "" when width is not positive.
func FitTail(text string, width int) string {
	if width <= 0 {
		return ""
	}

	over := Width(text) - width
	if over <= 0 {
		return text
	}

	return ansi.TruncateLeft(text, over+Width(ellipsis), ellipsis)
}

// Wrap breaks text into lines of at most width cells, between words where it can and inside a word
// longer than a line, and trims the spaces at each line's ends.
//
// Parameters:
//   - text: the text, on one line.
//   - width: the most cells a line may take.
//
// Returns:
//   - []string: the lines, one empty line for empty text, or nil when width is not positive.
func Wrap(text string, width int) []string {
	if width <= 0 {
		return nil
	}

	lines := strings.Split(ansi.Wrap(text, width, ""), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}

	return lines
}

// Loop returns a width of cells from a text repeated without end, starting at a cell of it. A wide
// grapheme cut at either end becomes spaces. A marquee shows a scrolling title with it.
//
// Parameters:
//   - text: the text, with whatever gap should follow its end.
//   - from: the cell of the text to start at, counted around the text as often as it takes.
//   - width: how many cells to return.
//
// Returns:
//   - string: the cells, width wide, or "" for an empty text or no width.
func Loop(text string, from, width int) string {
	total := Width(text)
	if total == 0 || width <= 0 {
		return ""
	}

	var shown strings.Builder

	at, rest := 0, text
	skip := ((from % total) + total) % total

	for filled := 0; filled < width; {
		if rest == "" {
			rest = text
		}

		cluster, cells := firstCluster(rest)

		rest = rest[len(cluster):]

		switch {
		case at+cells <= skip:
			// The cluster lies before the first cell shown.
		case at < skip, filled+cells > width:
			// A wide cluster cut at either end shows as spaces.
			cut := min(at+cells-max(skip, at), width-filled)

			shown.WriteString(strings.Repeat(" ", cut))

			filled += cut
		default:
			shown.WriteString(cluster)

			filled += cells
		}

		at += cells
	}

	return shown.String()
}

// Width returns the display width of s in cells.
//
// Parameters:
//   - s: the text.
//
// Returns:
//   - int: the number of cells.
func Width(s string) int {
	if printableASCII(s) {
		return len(s)
	}

	return ansi.StringWidth(s)
}

// firstCluster returns the first grapheme cluster of text and its width. A printable ASCII
// character followed by another ASCII byte or by nothing is a cluster of one cell alone, which
// saves segmenting most text.
//
// Parameters:
//   - text: the text, not empty.
//
// Returns:
//   - string: the cluster.
//   - int: its width in cells.
func firstCluster(text string) (string, int) {
	if isPrintableASCII(text[0]) && (len(text) == 1 || text[1] < utf8.RuneSelf) {
		return text[:1], 1
	}

	return ansi.FirstGraphemeCluster(text, ansi.GraphemeWidth)
}

// printableASCII reports whether a text is made of printable ASCII characters alone, each of which
// is one cell wide.
//
// Parameters:
//   - s: the text.
//
// Returns:
//   - bool: true when every byte is printable ASCII.
func printableASCII(s string) bool {
	for i := range len(s) {
		if !isPrintableASCII(s[i]) {
			return false
		}
	}

	return true
}

// isPrintableASCII reports whether b is a printable ASCII character, which is neither a control
// character nor a byte of a longer UTF-8 sequence.
//
// Parameters:
//   - b: the byte.
//
// Returns:
//   - bool: true for a space up to a tilde.
func isPrintableASCII(b byte) bool {
	return b >= ' ' && b <= '~'
}
