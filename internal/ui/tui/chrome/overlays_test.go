// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestToastTag covers the zone of a toast, by its place in the stack.
func TestToastTag(t *testing.T) {
	t.Parallel()

	assert.Equal(t, ToastZone{Index: 3}, ToastTag(3))
}
