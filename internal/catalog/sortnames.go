// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"strings"
	"unicode"
)

// SortNames are the names a source gives a track for sorting, such as a file's sort tags. Each is
// "" when the source gives none.
type SortNames struct {
	// Title sorts the track's title.
	Title string
	// Artist sorts the track's artist.
	Artist string
	// Album sorts the album's title.
	Album string
	// AlbumArtist sorts the album's artist.
	AlbumArtist string
}

// Articles are the leading words a name sorts without when it has no sort name, such as "The".
type Articles []string

// DefaultArticles returns the articles names sort without by default, the list Navidrome uses:
// The, El, La, Los, Las, Le, Les, Os, As, O and A.
//
// Returns:
//   - Articles: the articles, in a new slice.
func DefaultArticles() Articles {
	return Articles{"The", "El", "La", "Los", "Las", "Le", "Les", "Os", "As", "O", "A"}
}

// ParseArticles reads articles from text that lists them apart by spaces, as the library.articles
// setting holds them, such as "The A An".
//
// Parameters:
//   - text: the articles.
//
// Returns:
//   - Articles: the articles, none for empty text.
func ParseArticles(text string) Articles {
	return strings.Fields(text)
}

// SortKey returns the text a name sorts under: its sort name when it has one, or else the name
// without a leading article. An article counts in any case, and only when more of the name follows
// it after a space, so "The Beatles" sorts as "Beatles" and "Them" stays as it is.
//
// Parameters:
//   - name: the name, such as an artist's.
//   - sortName: the name's sort name, or "" when it has none.
//
// Returns:
//   - string: the text to sort by.
func (a Articles) SortKey(name, sortName string) string {
	if sortName = strings.TrimSpace(sortName); sortName != "" {
		return sortName
	}

	for _, article := range a {
		if len(name) <= len(article) || !strings.EqualFold(name[:len(article)], article) {
			continue
		}

		rest := name[len(article):]
		if !unicode.IsSpace(rune(rest[0])) {
			continue
		}

		if rest = strings.TrimLeftFunc(rest, unicode.IsSpace); rest != "" {
			return rest
		}
	}

	return name
}

// String returns the articles apart by spaces, as [ParseArticles] reads them.
//
// Returns:
//   - string: the text.
func (a Articles) String() string {
	return strings.Join(a, " ")
}
