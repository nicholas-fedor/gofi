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
