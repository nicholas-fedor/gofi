// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package terminal

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestKeySequence covers the xterm bytes sent for each kind of key name.
func TestKeySequence(t *testing.T) {
	t.Parallel()

	// tests lists key names with the bytes an xterm sends for them.
	tests := []struct {
		name string
		want string
	}{
		{name: "q", want: "q"},
		{name: "/", want: "/"},
		{name: "é", want: "é"},
		{name: "enter", want: "\r"},
		{name: "esc", want: "\x1b"},
		{name: "space", want: " "},
		{name: "up", want: "\x1b[A"},
		{name: "shift+left", want: "\x1b[1;2D"},
		{name: "shift+tab", want: "\x1b[Z"},
		{name: "pgdown", want: "\x1b[6~"},
		{name: "ctrl+a", want: "\x01"},
		{name: "ctrl+r", want: "\x12"},
		{name: "ctrl+s", want: "\x13"},
		{name: "ctrl+c", want: "\x03"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := keySequence(tt.name)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestKeySequenceUnknown covers that names with no xterm sequence are refused.
func TestKeySequenceUnknown(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"", "f13", "ctrl+1", "ctrl+ab", "hyper+x"} {
		_, err := keySequence(name)
		require.ErrorIs(t, err, ErrUnknownKey, "key %q", name)
	}
}
