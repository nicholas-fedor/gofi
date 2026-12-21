// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package caption

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio/eq"
)

// TestCurveName covers naming a curve: the curve of a preset by the preset, and any other as
// Custom.
func TestCurveName(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Flat", CurveName(&eq.Curve{Gains: [eq.Bands]float64{}, Preamp: 0}))
	assert.Equal(t, "Bass boost", CurveName(&eq.Presets()[1].Curve))
	assert.Equal(t, "Custom", CurveName(&eq.Curve{Gains: [eq.Bands]float64{3: 2}, Preamp: 0}))
}
