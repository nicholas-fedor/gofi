// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package index

import (
	"testing"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// FuzzSearch checks that no query fails either search of the index, whatever characters it holds.
//
// The seed corpus has plain words, a track's title, the syntax of FTS5 queries, the wildcards of
// LIKE, words of punctuation alone, a NUL character, and bytes that are not UTF-8.
func FuzzSearch(f *testing.F) {
	for _, seed := range []string{
		"bjork", "Jóga", `"angel`, "AC/DC", "title:x", "NEAR(a b)", "a AND", "^a*", "-", "!!!", "50%", `夜_%\`, "a\x00b", "\x00",
		"\xff",
	} {
		f.Add(seed)
	}

	db := newStore(f)
	insertRows(f, db, []indexRow{
		{path: "/music/Björk/Homogenic/02 Jóga.ogg", title: "Jóga", artist: "Björk", album: "Homogenic"},
	})

	cat := NewCatalog(db, testKey)

	f.Fuzz(func(t *testing.T, query string) {
		if len(query) > 256 {
			return
		}

		_, err := Search(t.Context(), db, query, 10)
		if err != nil {
			t.Fatalf("Search(%q): %v", query, err)
		}

		_, err = cat.Search(t.Context(), query, catalog.KindAll, 10)
		if err != nil {
			t.Fatalf("Catalog.Search(%q): %v", query, err)
		}
	})
}
