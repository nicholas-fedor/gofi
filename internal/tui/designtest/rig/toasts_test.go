// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// TestToasts covers the toasts read from the frame.
//
// The full layout shows no toast, though its panels are boxes too. Two error toasts show oldest
// first, each with its title and its body.
func TestToasts(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := New(t, &Config{})
		r.Size(120, 36)

		assert.Empty(t, r.Toasts())

		r.Send(ask.ToastMsg{Err: nil, Title: "First", Body: "the first body", Kind: ask.Error})
		r.Send(ask.ToastMsg{Err: nil, Title: "Second", Body: "the second body", Kind: ask.Error})

		assert.Equal(t, []Toast{
			{Title: "First", Body: "the first body"}, {Title: "Second", Body: "the second body"},
		}, r.Toasts())
	})
}

// TestToastAt covers a toast read from three rows at a column.
func TestToastAt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		rows []string
		want Toast
		ok   bool
	}{
		{
			name: "toast",
			rows: []string{"  ╭─ ✓ Saved ─────╮", "  │ the body      │", "  ╰───────────────╯"},
			want: Toast{Title: "Saved", Body: "the body"},
			ok:   true,
		},
		{
			name: "panel title with no mark",
			rows: []string{"  ╭─ Queue ───────╮", "  │ the body      │", "  ╰───────────────╯"},
			want: Toast{Title: "", Body: ""},
			ok:   false,
		},
		{
			name: "box taller than a toast",
			rows: []string{"  ╭─ ✓ Saved ─────╮", "  │ the body      │", "  │               │"},
			want: Toast{Title: "", Body: ""},
			ok:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, ok := toastAt(tt.rows, 2)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}
