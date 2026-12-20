// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package screen_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// errEditor is the failure a toast of the tests tells of.
var errEditor = errors.New("the station editor refused")

// TestToastAsk covers a view's ask for a toast.
//
// The TUI shows it, and logs the failure a toast tells of with the toast's title. A toast of no
// failure logs nothing.
//
// The toast shows its title and body. Its box shows in the accent for information and in the
// error color for a failure. A 120x36 window draws the toasts. The toast's timeout is not run,
// and the toast remains on screen.
func TestToastAsk(t *testing.T) {
	t.Parallel()

	// tests lists each ask, the color its box shows in and whether it is logged.
	tests := []struct {
		ask    ask.ToastMsg
		name   string
		tone   theme.Token
		logged bool
	}{
		{
			name: "stopped", logged: false, tone: theme.Accent,
			ask: ask.ToastMsg{Err: nil, Title: "Stopped adding Air", Body: "1 of 5 albums added", Kind: ask.Info},
		},
		{
			name: "failed", logged: true, tone: theme.Error,
			ask: ask.ToastMsg{Err: errEditor, Title: "Could not add Air", Body: ask.FailureBody(nil), Kind: ask.Error},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				var logs bytes.Buffer

				r := rig.New(t, &rig.Config{
					Settings: map[string]string{settings.AppearanceKey: "dark"},
					Options:  func(opts *assembly.Options) { opts.Log = zerolog.New(&logs) },
					Sources:  []source.Connection{},
				})
				r.Size(120, 36)
				r.Send(live.StateMsg(designtest.State()))

				r.Update(tt.ask)

				shown := r.Toasts()
				require.Len(t, shown, 1, "one toast shows")
				assert.Equal(t, rig.Toast{Title: tt.ask.Title, Body: tt.ask.Body}, shown[0])

				_, row := r.Cell(tt.ask.Title)
				before, _, _ := strings.Cut(r.Lines()[row], tt.ask.Title)
				edge := strings.LastIndex(before, "╭")
				require.GreaterOrEqual(t, edge, 0, "the toast's box starts left of its title")

				col := canvas.Width(before[:edge])
				assert.Equal(t, designtest.SGR(designtest.Palette(t).Style(tt.tone, theme.Surface, false)),
					designtest.CellStyle(t, r.Rows()[row], col), "the box shows the kind's color")
				assert.Equal(t, tt.logged, bytes.Contains(logs.Bytes(), []byte(`"toast":"Could not add Air"`)))
			})
		})
	}
}

// TestCopyAsk covers an ask to copy text. The TUI sends the text to the terminal's clipboard with
// OSC 52 and shows a toast titled Copied with the text as its body.
func TestCopyAsk(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := rig.New(t, &rig.Config{
			Settings: map[string]string{settings.AppearanceKey: "dark"}, Options: nil, Sources: []source.Connection{},
		})
		r.Size(120, 36)
		r.Send(live.StateMsg(designtest.State()))

		const text = "https://icecast.radiofrance.fr/fip-hifi.aac"

		cmd := r.Update(ask.CopyMsg{Text: text})
		assert.Equal(t, []rig.Toast{{Title: ask.CopiedTitle, Body: text}}, r.Toasts())
		assert.Contains(t, delivered(cmd), tea.SetClipboard(text)(), "the text goes to the clipboard")
	})
}

// delivered runs a command and the commands of every batch it delivers.
//
// Parameters:
//   - cmd: the command, or nil.
//
// Returns:
//   - []tea.Msg: the messages, batches left out.
func delivered(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}

	msg := cmd()

	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}

	var msgs []tea.Msg

	for _, next := range batch {
		msgs = append(msgs, delivered(next)...)
	}

	return msgs
}

// TestFlowKeysNeedTheMainPanel covers the keys of the layouts without a main panel, which no dialog
// takes.
//
// A key typed in the mini layout leaves the first run's folder field as it was.
func TestFlowKeysNeedTheMainPanel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := rig.New(t, &rig.Config{Settings: map[string]string{settings.FirstRunKey: "true"}, Options: nil, Sources: nil})
		r.Start()
		r.Size(120, 36)
		require.Contains(t, r.CaretFrame(), "~/Music▏", "the first run offers the music folder")

		r.Size(60, 12)
		r.Press("x")
		r.Size(120, 36)
		assert.Contains(t, r.CaretFrame(), "~/Music▏", "the mini layout's key reached no dialog")

		r.Press("x")
		assert.Contains(t, r.CaretFrame(), "~/Musicx▏", "the full layout's key reaches the first run")
	})
}
