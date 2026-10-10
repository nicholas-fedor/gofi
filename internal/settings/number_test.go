// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParseFloat covers parsing a decimal setting: the canonical text, the bounds with their
// ends included, and the text it refuses.
func TestParseFloat(t *testing.T) {
	t.Parallel()

	def, err := Builtin().Lookup("audio.replaygain_preamp")
	require.NoError(t, err)

	// tests lists each argument with the canonical text Parse returns, or ok false when Parse
	// rejects it.
	tests := []struct {
		arg  string
		want string
		ok   bool
	}{
		{arg: "+3.50", want: "3.5", ok: true},
		{arg: " -0.25 ", want: "-0.25", ok: true},
		{arg: "-0", want: "0", ok: true},
		{arg: "15", want: "15", ok: true},
		{arg: "-15", want: "-15", ok: true},
		{arg: "1e1", want: "10", ok: true},
		{arg: "15.01"},
		{arg: "-16"},
		{arg: "NaN"},
		{arg: "Inf"},
		{arg: "loud"},
	}

	for _, tt := range tests {
		got, parseErr := def.Parse([]string{tt.arg})
		if !tt.ok {
			require.ErrorIs(t, parseErr, ErrInvalidValue, tt.arg)

			continue
		}

		require.NoError(t, parseErr, tt.arg)
		assert.Equal(t, tt.want, got, tt.arg)
	}

	_, err = def.Decode("loud")
	require.ErrorIs(t, err, ErrInvalidValue, "a stored value that is not a number")
}

// TestFormatFloat covers the canonical text of numbers: the shortest decimal, and zero without
// a sign.
func TestFormatFloat(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "3.5", formatFloat(3.5))
	assert.Equal(t, "-0.25", formatFloat(-0.25))
	assert.Equal(t, "0", formatFloat(0))
	assert.Equal(t, "0", formatFloat(-1*0.0))
	assert.Equal(t, "15", formatFloat(15))
}
