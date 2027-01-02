// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package query

import (
	"bytes"
	"io"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// asker is a model whose first command is a question, followed by a quit.
type asker struct{}

// Init asks the question.
//
// Returns:
//   - tea.Cmd: the question and the quit.
func (asker) Init() tea.Cmd {
	return tea.Sequence(Terminal(ansi.RequestModeMouseExtSgrPixel), tea.Quit)
}

// Update takes no message.
//
// Returns:
//   - tea.Model: the model.
//   - tea.Cmd: nil.
func (a asker) Update(tea.Msg) (tea.Model, tea.Cmd) {
	return a, nil
}

// View draws an empty frame.
//
// Returns:
//   - tea.View: the frame.
func (asker) View() tea.View {
	return tea.NewView("")
}

// TestTerminal covers what a program writes for a question. The question the program counts comes
// before the TUI's own.
func TestTerminal(t *testing.T) {
	t.Parallel()

	// The terminal types nothing until the program has quit.
	in, typed := io.Pipe()
	t.Cleanup(func() { assert.NoError(t, typed.Close()) })

	var out bytes.Buffer

	_, err := tea.NewProgram(asker{}, tea.WithContext(t.Context()), tea.WithInput(in), tea.WithOutput(&out)).Run()
	require.NoError(t, err)
	assert.Contains(t, out.String(), ansi.RequestCursorColor+ansi.RequestModeMouseExtSgrPixel)
}
