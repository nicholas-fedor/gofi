// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ttytest

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestOpen covers a pseudo-terminal whose controlling side reads what a program writes to the
// other side.
func TestOpen(t *testing.T) {
	t.Parallel()

	side, control := Open(t)

	_, err := side.WriteString("drawn")
	require.NoError(t, err)

	Shows(t, control, "drawn")
}
