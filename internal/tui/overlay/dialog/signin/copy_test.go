// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package signin

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestTitle covers the title of a dialog that signs in to a source again, which includes the
// source's name.
func TestTitle(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Sign in to Navidrome", Title("Navidrome"))
}
