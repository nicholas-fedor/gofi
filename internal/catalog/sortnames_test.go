// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestSortKey covers the text a name sorts under. That is its sort name when it has one, or else
// the name without a leading article. An article counts only as a whole word followed by more of
// the name, in any case.
func TestSortKey(t *testing.T) {
	t.Parallel()

	articles := DefaultArticles()

	for _, tt := range []struct {
		// name names the case.
		name string
		// title is the name.
		title string
		// sortName is the name's sort name.
		sortName string
		// want is the key.
		want string
	}{
		{name: "article", title: "The Beatles", sortName: "", want: "Beatles"},
		{name: "any case", title: "THE BEATLES", sortName: "", want: "BEATLES"},
		{name: "one letter article", title: "A Tribe Called Quest", sortName: "", want: "Tribe Called Quest"},
		{name: "spanish article", title: "Los Lobos", sortName: "", want: "Lobos"},
		{name: "sort name wins", title: "The Beatles", sortName: "Beatles, The", want: "Beatles, The"},
		{name: "sort name trimmed", title: "Björk", sortName: "  Bjork ", want: "Bjork"},
		{name: "article alone", title: "The", sortName: "", want: "The"},
		{name: "article at the end", title: "Them", sortName: "", want: "Them"},
		{name: "spaces after the article", title: "The   Cure", sortName: "", want: "Cure"},
		{name: "no article", title: "Radiohead", sortName: "", want: "Radiohead"},
		{name: "empty", title: "", sortName: "", want: ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, articles.SortKey(tt.title, tt.sortName))
		})
	}
}

// TestSortKeyNoArticles covers an empty list of articles, which leaves every name as it is.
func TestSortKeyNoArticles(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "The Beatles", Articles(nil).SortKey("The Beatles", ""))
}

// TestDefaultArticles covers the default list, which is a new slice each call.
func TestDefaultArticles(t *testing.T) {
	t.Parallel()

	first := DefaultArticles()
	first[0] = "changed"

	assert.Equal(t, Articles{"The", "El", "La", "Los", "Las", "Le", "Les", "Os", "As", "O", "A"}, DefaultArticles())
}

// TestParseArticles covers reading articles from the setting's text and writing them back. Any run
// of spaces parts them, and empty text holds none.
func TestParseArticles(t *testing.T) {
	t.Parallel()

	assert.Equal(t, Articles{"The", "A", "An"}, ParseArticles("  The A\tAn "))
	assert.Empty(t, ParseArticles(""))
	assert.Equal(t, "The El La Los Las Le Les Os As O A", DefaultArticles().String())
	assert.Equal(t, DefaultArticles(), ParseArticles(DefaultArticles().String()))
}
