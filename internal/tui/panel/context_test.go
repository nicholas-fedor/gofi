// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel_test

import (
	"slices"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestContextClick covers the context menu of an album, which the main panel opens on a right click
// of its row:
//   - titled with the album, with the shared entries after the view's own and Go to artist below
//     the rule, since the local files name the album's artist and gofi lists them.
//   - its Favorite entry presses the favorite key on the album, after which the entry reads
//     Unfavorite.
//   - a right click on the table's head opens no menu.
func TestContextClick(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newListsRig(t)
		title := r.files.Listing[0].Title

		col, row := r.Cell(title)
		r.RightClick(col, row)

		frame := r.Frame()
		require.Contains(t, frame, "─ "+title+" ─")
		assert.Contains(t, frame, "│ Add to playlist…      P │")
		assert.Contains(t, frame, "│ Favorite              * │")
		assert.Contains(t, frame, "│ Go to artist            │")

		// Favorite is the sixth entry, after Open, Play, Shuffle, Add to queue and Add to playlist….
		r.Press(slices.Repeat([]string{keymap.Down}, 5)...)
		r.Press(keymap.Enter)
		synctest.Wait()

		r.RightClick(col, row)
		assert.Contains(t, r.Frame(), "│ Unfavorite            * │", "the album is a favorite")

		r.Press(keymap.Esc)

		before := r.Frame()
		col, row = r.Cell("Length")
		r.RightClick(col, row)
		assert.Equal(t, before, r.Frame(), "no menu on the table's head")
	})
}

// TestFavoritesContext covers the context menus of Favorites' rows, each of which is a favorite:
//   - an album takes Open, Add to playlist… and Unfavorite, then Go to artist.
//   - an artist takes Open and Unfavorite, and a station Play and Unfavorite.
//   - Unfavorite on the album unmarks it, which takes it off the list.
func TestFavoritesContext(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, station := favoritesRig(t)

		// tests lists the rows right clicked and the lines their menus show.
		tests := []struct {
			name  string
			lines []string
		}{
			{"Air", []string{"│ Open        enter │", "│ Unfavorite      * │"}},
			{station.Name, []string{"│ Play        enter │", "│ Unfavorite      * │"}},
			{r.files.Listing[1].Title, []string{
				"│ Open              enter │", "│ Add to playlist…      P │", "│ Unfavorite            * │",
				"│ Go to artist            │",
			}},
		}

		for _, tt := range tests {
			col, row := r.Cell(tt.name)
			r.RightClick(col, row)

			frame := r.Frame()
			require.Contains(t, frame, "─ "+tt.name+" ─", tt.name)

			for _, line := range tt.lines {
				assert.Contains(t, frame, line, tt.name)
			}

			r.Press(keymap.Esc)
		}

		// Unfavorite is the album's third entry, after Open and Add to playlist….
		col, row := r.Cell(r.files.Listing[1].Title)
		r.RightClick(col, row)
		r.Press(keymap.Down, keymap.Down, keymap.Enter)
		synctest.Wait()

		assert.Contains(t, r.Frame(), "1–3 of 3", "the album is no favorite")
	})
}
