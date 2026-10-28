// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package availability

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestAvailabilityString covers the names the CLI shows.
func TestAvailabilityString(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "available", Available.String())
	assert.Equal(t, "source removed", SourceGone.String())
	assert.Equal(t, "missing", Missing.String())
	assert.Equal(t, "unknown", Availability(9).String())
}
