// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package upnext

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestRows covers the Up next panel showing the main panel's rows inside its border: 27 rows in a
// window 36 rows high.
func TestRows(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 27, Rows(36))
}
