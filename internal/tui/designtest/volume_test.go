// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestVolumeNear covers the volume matcher.
//
// It takes the volume a step down from the boards' volume, which misses 0.67 by a rounding, and
// the exact volume. It refuses a volume just past the rounding it allows and one a step away.
func TestVolumeNear(t *testing.T) {
	t.Parallel()

	near := VolumeNear(0.67)
	stepDown := playback.VolumeTarget(BoardVolume, -0.05)
	require.NotEqual(t, 0.67, stepDown, "the step down misses 0.67 by a rounding")

	tests := []struct {
		name string
		got  float64
		want bool
	}{
		{name: "rounded", got: stepDown, want: true},
		{name: "exact", got: 0.67, want: true},
		{name: "past the rounding", got: 0.67 + 2*volumeRounding, want: false},
		{name: "a step away", got: BoardVolume, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, diffs := mock.Arguments{near}.Diff([]any{tt.got})
			assert.Equal(t, tt.want, diffs == 0)
		})
	}
}
