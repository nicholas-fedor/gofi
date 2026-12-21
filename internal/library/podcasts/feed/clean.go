// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package feed

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// Limits on what a feed says, in bytes. A feed's text is shown on the screen and stored in the
// database, and is bounded before either.
const (
	// maxTitle is the longest title, author, or GUID kept.
	maxTitle = 300
	// maxDescription is the longest description kept.
	maxDescription = 4000
	// maxURL is the longest address kept.
	maxURL = 4096
)

// blockTags are the HTML elements whose end separates words, so their text does not run together.
var blockTags = map[string]bool{"p": true, "br": true, "div": true, "li": true, "h1": true, "h2": true, "h3": true}

// cleanText makes text from a feed safe to show and store. The text it returns:
//   - is valid UTF-8.
//   - has no control characters, such as the escape sequences a terminal would act on.
//   - has its runs of blanks joined.
//   - is at most limit bytes, cut between runes.
//
// Parameters:
//   - value: the text.
//   - limit: the most bytes kept.
//
// Returns:
//   - string: the text, or "" when nothing printable is left.
func cleanText(value string, limit int) string {
	value = strings.ToValidUTF8(value, "")

	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\uFEFF' {
			return ' '
		}

		return r
	}, value)

	value = strings.Join(strings.Fields(value), " ")

	for len(value) > limit {
		_, size := utf8.DecodeLastRuneInString(value)

		value = value[:len(value)-size]
	}

	return strings.TrimSpace(value)
}

// plainText turns a feed's HTML description into plain text. It takes the text of the elements,
// with entities decoded and tags dropped. It then cleans the text as all feed text, which leaves
// valid UTF-8 without control characters, with blanks joined, and of at most limit bytes.
//
// Parameters:
//   - markup: the description, as HTML or plain text.
//   - limit: the most bytes kept.
//
// Returns:
//   - string: the text.
func plainText(markup string, limit int) string {
	var text strings.Builder

	tokens := html.NewTokenizer(strings.NewReader(markup))

	for text.Len() <= limit {
		switch tokens.Next() {
		case html.ErrorToken:
			// The end of the text, or markup too broken to read on.
			return cleanText(text.String(), limit)
		case html.TextToken:
			_, _ = text.Write(tokens.Text())
		case html.StartTagToken, html.EndTagToken, html.SelfClosingTagToken:
			name, _ := tokens.TagName()
			if blockTags[string(name)] {
				_ = text.WriteByte(' ')
			}
		case html.CommentToken, html.DoctypeToken:
		default:
		}
	}

	return cleanText(text.String(), limit)
}

// cleanURL keeps an address from a feed only when it is http or https and not overlong.
//
// Parameters:
//   - raw: the address.
//
// Returns:
//   - string: the address, trimmed, or "" when it is not one gofi fetches.
func cleanURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) > maxURL || CheckURL(raw) != nil {
		return ""
	}

	return raw
}
