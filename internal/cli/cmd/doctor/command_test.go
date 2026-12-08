// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestNewCommand covers the command wiring. The test only checks the definition and the argument
// validation that runs before the command, because running the command opens the audio device.
func TestNewCommand(t *testing.T) {
	t.Parallel()

	cmd := NewCommand(&root.Flags{})

	assert.Equal(t, "doctor", cmd.Name())
	assert.NotEmpty(t, cmd.Short)
	assert.Contains(t, cmd.Long, "keyring")
	require.NotNil(t, cmd.RunE)

	cmd.SetArgs([]string{"extra"})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)

	err := cmd.ExecuteContext(t.Context())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown command")
}
