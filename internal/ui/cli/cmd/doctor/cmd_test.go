// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNewCommand covers the command wiring. Running the command opens the audio device, so the
// test only checks the definition and the argument validation that runs before it.
func TestNewCommand(t *testing.T) {
	t.Parallel()

	cmd := NewCommand()

	assert.Equal(t, "doctor", cmd.Name())
	assert.NotEmpty(t, cmd.Short)
	require.NotNil(t, cmd.RunE)

	cmd.SetArgs([]string{"extra"})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)

	err := cmd.ExecuteContext(t.Context())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown command")
}
