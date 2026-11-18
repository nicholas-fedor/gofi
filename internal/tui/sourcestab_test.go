// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// assertSignIn checks that msg asks for the sign-in to the source with key again, with the
// source's account.
//
// Parameters:
//   - t: the test.
//   - key: the source's key.
//   - msg: the message.
func assertSignIn(t *testing.T, key string, msg tea.Msg) {
	t.Helper()

	asked, ok := msg.(ask.SignInSourceMsg)
	require.True(t, ok, "%T asks for no sign-in", msg)
	assert.Equal(t, key, asked.Source.Key)
}
