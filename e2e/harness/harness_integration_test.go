// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package harness_test

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// TestMain runs the tests through the shared build of gofi.
func TestMain(m *testing.M) {
	os.Exit(suite.Main(m))
}

// TestCloseReportsExit covers that Close fails when gofi exits with an error, as it does here for
// an argument the root command does not take.
func TestCloseReportsExit(t *testing.T) {
	t.Parallel()

	term, err := harness.Launch(t.Context(), &harness.Options{
		Setup: nil, Binary: suite.Binary, Passphrase: "", Args: []string{"no-such-command"}, Env: nil,
		Width: 80, Height: 24, Keep: false,
	})
	require.NoError(t, err)

	err = term.Close()
	require.ErrorIs(t, err, terminal.ErrExited)
	require.ErrorContains(t, err, "exit status 1")
	require.ErrorContains(t, err, "no-such-command")
}

// TestCellStyle covers the style queries, in which the selected album row has the theme's colors
// and the rows around it do not.
func TestCellStyle(t *testing.T) {
	t.Parallel()

	tui := suite.StartLibrary(t, 80, 24)

	tui.Press("enter")
	tui.WaitFor(t, "gofi › Albums › Mezzanine", suite.ScreenTimeout)
	tui.Press("enter")
	tui.WaitFor(t, "0:01", suite.ScreenTimeout)
	tui.Press("esc")
	tui.WaitFor(t, "▶ Mezzanine", suite.ScreenTimeout)

	selected, ok := tui.Term().Cell(3, 5)
	assert.True(t, ok)

	other, ok := tui.Term().Cell(3, 6)
	assert.True(t, ok)

	assert.Equal(t, "M", selected.Text)
	assert.NotNil(t, selected.Fg, "the theme colors the selected row")
	assert.NotEqual(t, selected.Fg, other.Fg, "the selected row stands out")
	assert.True(t, strings.HasPrefix(tui.Term().Screen()[5], "│▶ Mezzanine"))
}
