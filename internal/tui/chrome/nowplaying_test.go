// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
)

// TestNowPlayingArtZone covers the cover art of the Now playing panel opening the Now playing
// view: its zone takes the whole art, 8 cells wide and 4 rows high, below the panel's border.
func TestNowPlayingArtZone(t *testing.T) {
	t.Parallel()

	st := designtest.State()
	pal := designtest.Palette(t)
	cv := canvas.New(120, 36, pal.Base)

	drawNowPlaying(cv, &Playing{State: &st, Icons: nil, Cover: nil, Source: SourceName{}, Mark: "", Cursor: 0}, pal)

	zone, found := cv.Zones().At(artCol, 31)
	require.True(t, found)
	assert.Equal(t, canvas.Zone{Tag: player.NowViewZone{}, Col: 2, Row: 31, Width: 8, Height: 4}, zone)
}
