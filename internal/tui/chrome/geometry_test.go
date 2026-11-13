// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestUpNextRows covers the Up next panel showing the main panel's rows inside its border.
func TestUpNextRows(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 27, UpNextRows(36))
}
