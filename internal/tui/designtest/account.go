// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// AssertSignIn checks that msg asks for the sign-in to the source with key again.
//
// It fails the test at once when msg asks for no sign-in.
//
// Parameters:
//   - tb: the test.
//   - key: the source's key.
//   - msg: the message.
func AssertSignIn(tb testing.TB, key string, msg tea.Msg) {
	tb.Helper()

	asked, ok := msg.(ask.SignInSourceMsg)
	require.True(tb, ok, "%T asks for no sign-in", msg)
	assert.Equal(tb, key, asked.Source.Key)
}
