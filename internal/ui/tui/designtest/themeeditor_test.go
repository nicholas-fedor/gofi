// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/foundations/theme"
)

// TestUserTheme covers the user's theme taking its own ID and name with gofi Dark's colors.
func TestUserTheme(t *testing.T) {
	t.Parallel()

	th := UserTheme(t)
	assert.Equal(t, "dusk", th.ID)
	assert.Equal(t, "Dusk", th.Name)
	assert.Equal(t, "#0E1416", th.Value(theme.Background))
	assert.Equal(t, "#61E0EE", th.Value(theme.Accent))
}
