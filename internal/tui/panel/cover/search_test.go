// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cover_test

import (
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestSearchLeavesForViews covers the keys that open another view while the search results have
// focus. Each closes the search and opens its view. While the input has focus, they type into the
// query instead.
func TestSearchLeavesForViews(t *testing.T) {
	t.Parallel()

	// tests maps each key to the place its view shows in the breadcrumb.
	tests := map[string]string{
		keymap.NowPlaying: "Now playing",
		// The queue's track has no album on a source of the rig, so its place is the queue.
		keymap.ShowPlaying: "Queue",
		keymap.Settings:    "Settings",
		keymap.Log:         "Settings",
	}

	for key, place := range tests {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				lineup := rig.Over(rig.ListingBrowser(source.LocalKey, 2, 2))
				lineup[0].InSearch = true
				lineup[0].Searcher = &library.Searcher{
					Reply: library.AnswerWith(0, library.NavidromeSearchResults(), nil),
				}

				r := fullRig(t, &rig.Config{Sources: lineup})

				r.Update(r.Key(keymap.Search))
				r.Run(r.Type("t" + key))
				require.Equal(t, "Search", crumbs(t, r)[0])
				assert.Contains(t, r.Lines()[0], "t"+key, "the input takes the key as text")

				r.Press(keymap.Down)
				require.Equal(t, "Search", crumbs(t, r)[0], "the results have focus")

				r.Press(key)
				assert.Equal(t, place, crumbs(t, r)[0])

				r.Press(keymap.Search)
				assert.Equal(t, "Search", crumbs(t, r)[0], "the search opens again")
			})
		})
	}
}
