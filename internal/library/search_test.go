// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSearch covers Search over the fixture library plus a CJK track: diacritic
// folding, prefix and multi-word matches, the LIKE fallback for CJK text, quoting and
// LIKE wildcards in queries, blank queries, and the result limit.
func TestSearch(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	scan(t, db, root)

	require.NoError(t, db.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), `INSERT INTO tracks
			(root, path, size, mtime, codec, title, artist, album)
			VALUES (?, ?, 1, 1, 'flac', '夜に駆ける', 'YOASOBI', 'THE BOOK')`,
			root, []byte(filepath.Join(root, "yoru.flac")))

		return err
	}))

	// tests lists each query and the titles it should match, in any order.
	tests := []struct {
		query string
		want  []string
	}{
		{query: "bjork", want: []string{"Jóga"}},
		{query: "joga", want: []string{"Jóga"}},
		{query: "mezz", want: []string{"Angel", "Teardrop"}},
		{query: "massive tear", want: []string{"Teardrop"}},
		{query: "trip", want: []string{"Angel", "Teardrop"}},
		{query: "夜に", want: []string{"夜に駆ける"}},
		{query: "駆け yoasobi", want: []string{"夜に駆ける"}},
		{query: `"angel`, want: []string{"Angel"}},
		{query: "50%", want: nil},
		{query: "nothing matches", want: nil},
		{query: "   ", want: nil},
	}

	for _, tt := range tests {
		tracks, err := Search(t.Context(), db, tt.query, 10)
		require.NoError(t, err, tt.query)

		var titles []string
		for _, track := range tracks {
			titles = append(titles, track.Title)
		}

		assert.ElementsMatch(t, tt.want, titles, tt.query)
	}

	tracks, err := Search(t.Context(), db, "mezz", 1)
	require.NoError(t, err)
	assert.Len(t, tracks, 1, "limit")
}
