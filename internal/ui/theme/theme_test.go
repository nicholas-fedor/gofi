// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestEncodeParseRoundTrip covers Encode and Parse round-tripping every built-in theme.
func TestEncodeParseRoundTrip(t *testing.T) {
	t.Parallel()

	for _, th := range builtins(t) {
		parsed, err := Parse(th.ID, th.Encode())
		require.NoError(t, err, th.ID)
		assert.Equal(t, th, parsed, th.ID)
	}
}

// TestParseErrors covers Parse wrapping ErrInvalidTheme for malformed theme documents.
func TestParseErrors(t *testing.T) {
	t.Parallel()

	valid := string(builtins(t)[0].Encode())

	// tests maps each malformed case to a theme document derived from a valid one.
	tests := map[string]string{
		"not toml":       "name = = x",
		"bad appearance": strings.Replace(valid, `appearance = "dark"`, `appearance = "dim"`, 1),
		"missing token":  strings.Replace(valid, "bg = \"#0E1416\"\n", "", 1),
		"short hex":      strings.Replace(valid, `bg = "#0E1416"`, `bg = "#0E1"`, 1),
		"no hash":        strings.Replace(valid, `bg = "#0E1416"`, `bg = "00E1416"`, 1),
		"not hex":        strings.Replace(valid, `bg = "#0E1416"`, `bg = "#0E14ZZ"`, 1),
		"unknown token":  valid + "sparkle = \"#FFFFFF\"\n",
	}

	for name, doc := range tests {
		_, err := Parse("broken", []byte(doc))
		require.ErrorIs(t, err, ErrInvalidTheme, name)
	}
}

// TestAppearance covers Appearance names and ParseAppearance rejecting an unknown name.
func TestAppearance(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "dark", Dark.String())
	assert.Equal(t, "light", Light.String())
	assert.Equal(t, "unknown", Appearance(0).String())

	_, err := ParseAppearance("dim")
	require.ErrorIs(t, err, ErrInvalidTheme)
}
