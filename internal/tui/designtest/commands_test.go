// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
)

// TestRunCmds covers RunCmds returning the message of a command, and the messages of a nested batch
// in order without the nil ones. A nil command delivers nothing.
func TestRunCmds(t *testing.T) {
	t.Parallel()

	// deliver returns a command that delivers msg.
	deliver := func(msg tea.Msg) tea.Cmd {
		return func() tea.Msg { return msg }
	}

	// tests lists a command with the messages it delivers.
	tests := []struct {
		name string
		cmd  tea.Cmd
		want []tea.Msg
	}{
		{name: "nil command", cmd: nil, want: nil},
		{name: "nil message", cmd: deliver(nil), want: nil},
		{name: "one message", cmd: deliver("one"), want: []tea.Msg{"one"}},
		{
			name: "nested batch",
			cmd:  tea.Batch(deliver("one"), deliver(nil), tea.Batch(deliver("two"), deliver("three"))),
			want: []tea.Msg{"one", "two", "three"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, RunCmds(tt.cmd))
		})
	}
}
