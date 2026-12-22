// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// builtins loads the built-in themes, failing the test when they do not parse.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - []*Theme: the themes.
func builtins(t *testing.T) []*Theme {
	t.Helper()

	themes, err := Builtin()
	require.NoError(t, err)

	return themes
}
