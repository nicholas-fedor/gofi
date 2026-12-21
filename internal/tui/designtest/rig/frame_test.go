// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"strings"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// TestCursorTexts covers reading the texts the main panel draws in the bold selection.
//
// The Queue view over the Queue board's state draws the playing entry's title so, and a step down
// moves it to the next entry's. The sidebar's selected row is not read, since it shows in the
// selection colors without bold.
func TestCursorTexts(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		st := designtest.QueueState()

		r := New(t, &Config{})
		r.Size(120, 36)
		r.Send(live.StateMsg(st))
		r.Press(panelview.TabQueue.Key())

		assert.Equal(t, []string{st.Queue[designtest.QueuePlaying].Item.Title}, r.CursorTexts("Queue"))

		r.Press("down")
		assert.Equal(t, []string{st.Queue[designtest.QueuePlaying+1].Item.Title}, r.CursorTexts("Queue"))
	})
}

// TestFrame covers the frame read as plain text, one row per line, as wide as the window.
func TestFrame(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := miniRig(t)

		rows := strings.Split(r.Frame(), "\n")
		require.Len(t, rows, 12)
		assert.Equal(t, designtest.Frame(t, "mini-37x12.txt"), rows)
	})
}

// TestRows covers the frame read with its styles.
//
// The title of the focused main panel shows in the accent and the sidebar's title in the muted
// text, each over its panel's ground. The open view's row of the sidebar shows as selected. Tab
// moves the focus to the sidebar, and the two titles trade their colors.
func TestRows(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		pal := designtest.Palette(t)
		title := func(fg, bg theme.Token) string { return designtest.StyleCode(t, pal.Style(fg, bg, true)) }

		r := New(t, &Config{})
		r.Size(120, 36)

		_, top := r.Cell("Library")
		_, albums := r.Cell("◉ Albums")
		rows := r.Rows()

		assert.Equal(t, title(theme.TextMuted, theme.Surface), designtest.StyleAt(t, rows[top], "Library"))
		assert.Equal(t, title(theme.Accent, theme.Background), designtest.StyleAt(t, rows[top], "Albums"))
		assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.SelectionFg, theme.SelectionBg, false)),
			designtest.StyleAt(t, rows[albums], "◉"))

		r.Press(keymap.NextFocus)

		rows = r.Rows()
		assert.Equal(t, title(theme.Accent, theme.Surface), designtest.StyleAt(t, rows[top], "Library"))
		assert.Equal(t, title(theme.TextMuted, theme.Background), designtest.StyleAt(t, rows[top], "Albums"))
	})
}

// TestToasts covers the toasts read from the frame.
//
// The full layout shows no toast, though its panels are boxes too. When two error toasts show, the
// older is first, and each has its title and its body.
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
