// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sixel

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/sixel/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
)

// TestSixelPaint covers the paints a painter plans:
//   - none for a frame without images.
//   - one for a frame that places an image, which draws it at its cell.
//   - none for the same frame again.
//   - another once the screen is redrawn whole.
//   - a paint that a later one replaced, which draws nothing.
//   - the paint of a frame that places no image, which is dropped.
func TestSixelPaint(t *testing.T) {
	t.Parallel()

	p := New()
	assert.Nil(t, p.Plan(), "a frame without images plans no paint")

	tile := mocks.NewMockImage(t)
	tile.EXPECT().Sixel().Return("<s>").Maybe()

	pictures := []canvas.Picture{{Tag: tile, Col: 2, Row: 4, Width: 8, Height: 4}}

	p.Show(pictures)
	assert.Equal(t, pictures, p.shown)
	require.NotNil(t, p.Plan())

	due := p.due()
	assert.Nil(t, p.Plan(), "the same frame again plans nothing")
	assert.Equal(t, due, p.due())

	raw, ok := p.Paint(due)().(tea.RawMsg)
	require.True(t, ok)
	assert.Equal(t, graphics.Paint([]graphics.Place{{Image: "<s>", Col: 2, Row: 4}}), raw.Msg)

	p.Redrawn()
	assert.NotNil(t, p.Plan(), "a redrawn screen paints again")
	assert.Nil(t, p.Paint(due), "a stale paint")

	p.Show(nil)
	assert.Nil(t, p.Plan(), "a frame without images plans no paint")
	assert.Nil(t, p.Paint(p.due()), "nothing to draw")
	assert.Empty(t, p.shown)
}

// TestSixelSignature covers what a paint is planned for. That is nothing for no image, and
// otherwise the screen and each image's place and tile.
func TestSixelSignature(t *testing.T) {
	t.Parallel()

	p := New()
	assert.Empty(t, p.signature())

	tile := mocks.NewMockImage(t)
	p.shown = []canvas.Picture{{Tag: tile, Col: 2, Row: 4, Width: 8, Height: 4}}

	first := p.signature()
	p.epoch++
	assert.NotEqual(t, first, p.signature(), "another screen")
	assert.Contains(t, p.signature(), ";2,4,8,4,")
}
