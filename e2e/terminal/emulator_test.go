// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package terminal

import (
	"io"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestEmulatorAttributes covers the emulator's one answer to the primary device attributes query,
// which lists no sixel, attribute 4.
func TestEmulatorAttributes(t *testing.T) {
	t.Parallel()

	got := sentTo(t, func(term *Term) {
		_, _ = term.emu.WriteString(ansi.RequestPrimaryDeviceAttributes)
	})
	assert.Equal(t, textAttributes, got)
}

// sentTo returns what a terminal sends gofi while an action runs, in a terminal
// without a program.
//
// Parameters:
//   - t: the test.
//   - act: the action.
//
// Returns:
//   - string: the bytes sent.
func sentTo(t *testing.T, act func(term *Term)) string {
	t.Helper()

	term := &Term{emu: newEmulator(defaultWidth, defaultHeight)}

	// The emulator waits for each write to be read.
	go func() {
		act(term)

		assert.NoError(t, term.emu.Close())
	}()

	sent, err := io.ReadAll(term.emu)
	require.NoError(t, err)

	return string(sent)
}
