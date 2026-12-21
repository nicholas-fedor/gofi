// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel_test

import (
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// TestFrame covers the playback state, the marks, and the player controls that the parts' draws
// take beside their own state. The zones of the controls do what their keys do.
//
// The player shows the current item, and marks it once it is a favorite. Its next control calls the
// controller for the next item.
func TestFrame(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newListsRig(t)

		// The design state's items have no ref, which a favorite needs.
		st := designtest.State()
		for i := range st.Queue {
			st.Queue[i].Item.Ref = "/music/" + st.Queue[i].Item.Title + ".flac"
		}

		r.Send(live.StateMsg(st))

		item, ok := st.CurrentItem()
		require.True(t, ok)
		assert.Contains(t, r.Frame(), item.Title, "the player draws the playback state")
		assert.NotContains(t, r.Frame(), item.Title+" *")

		r.favor(t, favorites.Favorite{Source: item.Source, Ref: item.Ref, Title: item.Title, Kind: favorites.KindTrack})

		assert.Contains(t, r.Frame(), item.Title+" *", "the player draws the marks")

		r.Ctrl.EXPECT().Next(mock.Anything).Return(nil).Once()

		col, row := r.Cell(style.GlyphNext + style.GlyphNextBar)
		r.Click(col, row)
	})
}
