// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestTimeOf covers the times a column of Unix seconds keeps, where 0 is the zero time.
func TestTimeOf(t *testing.T) {
	t.Parallel()

	assert.True(t, TimeOf(0).IsZero())
	assert.Zero(t, SecondsOf(time.Time{}))
	assert.Equal(t, int64(1000), SecondsOf(TimeOf(1000)))
}
