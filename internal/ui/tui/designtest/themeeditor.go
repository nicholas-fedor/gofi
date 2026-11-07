// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/foundations/theme"
)

// Sample data of the theme editor boards.
const (
	// BoardAccent is the accent the boards give the copy of gofi Dark.
	BoardAccent = "#7BD88F"
	// BoardHardAccent is the accent of the contrast board, which falls short on the background.
	BoardHardAccent = "#33464D"
	// BoardAccentRow is the accent's place in design order, where the boards' cursor rests.
	BoardAccentRow = 8
)

// UserTheme returns a theme the user saved. It is a copy of gofi Dark under an ID and a name of
// its own: dusk, named Dusk.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *theme.Theme: the theme.
func UserTheme(t *testing.T) *theme.Theme {
	t.Helper()

	dark, err := theme.Resolve(BuiltinThemes(t), "gofi-dark", theme.Dark)
	require.NoError(t, err)

	values := make(map[theme.Token]string, len(theme.Tokens()))
	for _, tok := range theme.Tokens() {
		values[tok] = dark.Value(tok)
	}

	th, err := theme.New("dusk", "Dusk", theme.Dark, values)
	require.NoError(t, err)

	return th
}
