// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package caption

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestAppearanceLabel covers the name of each ui.appearance value, and Auto for any other.
func TestAppearanceLabel(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Auto", AppearanceLabel(theme.ModeAuto))
	assert.Equal(t, "Dark", AppearanceLabel(theme.ModeDark))
	assert.Equal(t, "Light", AppearanceLabel(theme.ModeLight))
	assert.Equal(t, "Auto", AppearanceLabel("sepia"))
}

// TestSelected covers the count of the rows the user picked: none shows nothing, and the count
// takes thousands separators.
func TestSelected(t *testing.T) {
	t.Parallel()

	assert.Empty(t, Selected(0))
	assert.Equal(t, "4 selected", Selected(4))
	assert.Equal(t, "1,204 selected", Selected(1204))
}

// TestDecade covers a decade named by its first year.
func TestDecade(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "1990s", Decade(1990))
	assert.Equal(t, "2020s", Decade(2020))
}
