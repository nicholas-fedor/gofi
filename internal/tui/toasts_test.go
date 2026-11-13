// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/chrome"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// Toast stack geometry on the notifications board.
const (
	// boardStackTop is the canvas row of the stack's first toast on the board.
	boardStackTop = 19
	// boardStackRows is how many rows the board's stack takes: three toasts of three rows.
	boardStackRows = 9
	// boardStackCol is the canvas column of the stack's left gutter on the board.
	boardStackCol = 67
	// boardStackCells is how many columns the board's stack takes: a toast's 50 cells and the
	// gutter on either side.
	boardStackCells = 52
)

// boardMainPanel is the main panel of the full layout at 120x36, where the board's stack sits.
var boardMainPanel = layout.Rect{Col: 24, Row: 1, Width: 96, Height: 29}

// boardToasts returns the stack the notifications board shows: the audio device error, the Plex
// warning and the scrobble info, oldest first.
//
// Returns:
//   - toast.Stack: the stack.
func boardToasts() toast.Stack {
	var stack toast.Stack

	stack.Push(ask.Error, "Audio device unavailable", "ALSA: device busy · run gofi doctor")
	stack.Push(ask.Warning, "Plex not linked", "Open Sources to sign in")
	stack.Push(ask.Info, "3 scrobbles queued", "Sent when Last.fm is reachable")

	return stack
}

// notificationsFrame returns the rows of the notifications board's frame.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - []string: the rows.
func notificationsFrame(t *testing.T) []string {
	t.Helper()

	return designtest.Region(t, "notifications-errors-120x36.txt", &layout.Rect{Col: 0, Row: 0, Width: 120, Height: 36})
}

// dotted returns a canvas filled with dots, so a test sees which cells a drawing leaves alone.
//
// Parameters:
//   - width: the number of columns.
//   - height: the number of rows.
//   - pal: the styles to draw with.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func dotted(width, height int, pal *style.Palette) *canvas.Canvas {
	cv := canvas.New(width, height, pal.Base)

	for row := range height {
		cv.Text(0, row, strings.Repeat(".", width), pal.Base, -1)
	}

	return cv
}

// cut returns the cells of a row from col on, width cells long.
//
// Parameters:
//   - row: the row.
//   - col: the first column.
//   - width: how many cells to keep.
//
// Returns:
//   - string: the cells.
func cut(row string, col, width int) string {
	return string([]rune(row)[col : col+width])
}

// TestToastsPanelRegion covers the stack drawn into a canvas the size of the board's main
// panel: the stack's cells match the board, and every other cell is left alone.
func TestToastsPanelRegion(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	panel := layout.Rect{Col: 0, Row: 0, Width: boardMainPanel.Width, Height: boardMainPanel.Height}
	cv := dotted(panel.Width, panel.Height, pal)
	stack := boardToasts()

	stack.Draw(cv, &panel, pal, chrome.ToastTag)

	frame := notificationsFrame(t)
	rows := strings.Split(cv.Plain(), "\n")
	top, left := boardStackTop-boardMainPanel.Row, boardStackCol-boardMainPanel.Col
	untouched := strings.Repeat(".", panel.Width)

	for row := range rows {
		if row < top || row >= top+boardStackRows {
			assert.Equal(t, untouched, rows[row], "row %d", row)

			continue
		}

		board := boardMainPanel.Row + row
		assert.Equal(t, cut(frame[board], boardStackCol, boardStackCells), cut(rows[row], left, boardStackCells),
			"row %d", row)
		assert.Equal(t, strings.Repeat(".", left), cut(rows[row], 0, left), "row %d left of the stack", row)
		right := panel.Width - left - boardStackCells
		assert.Equal(t, strings.Repeat(".", right), cut(rows[row], left+boardStackCells, right),
			"row %d right of the stack", row)
	}
}

// titlesOf returns the titles of the toasts a stack shows, oldest first.
//
// Parameters:
//   - stack: the stack.
//
// Returns:
//   - []string: the titles, or nil for an empty stack.
func titlesOf(stack *toast.Stack) []string {
	shown := stack.Shown()
	if len(shown) == 0 {
		return nil
	}

	out := make([]string, 0, len(shown))
	for _, each := range shown {
		out = append(out, each.Title)
	}

	return out
}

// TestToastsInModel covers the failures the model shows as toasts. A refused controller call shows
// a toast. A new playback error shows once, however many snapshots carry it. The test also covers
// the toast's timer leaving an info toast, and esc dismissing the stack before it reaches the view
// under it.
func TestToastsInModel(t *testing.T) {
	t.Parallel()

	// ffmpegTitle is the title of the toast for a track that needs ffmpeg, from the toast boards.
	const ffmpegTitle = "ffmpeg not installed"

	m, _ := fullTestModel(t)

	assert.Nil(t, press(t, m, tabPress(panelview.TabQueue)))

	_, cmd := m.Update(ask.CallFailedMsg{Err: errRefused})
	assert.Nil(t, cmd, "an error toast has no timer")
	assert.Equal(t, []string{ask.PlayTitle}, titlesOf(&m.view.toasts))

	st := designtest.QueueState()
	st.Err = fmt.Errorf("play %q: %w", "Angel", decode.ErrNeedsFFmpeg)

	m.Update(live.StateMsg(st))
	m.Update(live.StateMsg(st))
	assert.Equal(t, []string{ask.PlayTitle, ffmpegTitle}, titlesOf(&m.view.toasts), "one toast per new error")

	timer := m.view.toasts.Push(ask.Info, "3 scrobbles queued", "Sent when Last.fm is reachable")
	require.NotNil(t, timer)
	m.Update(toast.TickMsg{At: time.Now().Add(time.Minute)})
	assert.Equal(t, []string{ask.PlayTitle, ffmpegTitle}, titlesOf(&m.view.toasts), "the info toast left")

	press(t, m, keyCode(tea.KeyEscape))
	assert.Empty(t, m.view.toasts.Shown())
	assert.Contains(t, plainFrame(m), "╭─ Queue", "esc dismissed the toasts rather than leave the view")
}

// TestPlayFailureToastNamesEntry covers the toast of an entry that would not play. It names the
// entry from its queue item, cut to the toast's width. It keeps the body that points at the log.
func TestPlayFailureToastNamesEntry(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)
	st := designtest.QueueState()
	long := strings.Repeat("Unfinished Sympathy ", 4)
	st.Err = &queue.PlayError{Err: errRefused, Op: "open", Title: long, ID: 1}

	m.Update(live.StateMsg(st))
	require.Equal(t, []string{ask.PlayTitle + " " + long}, titlesOf(&m.view.toasts))

	frame := plainFrame(m)
	assert.Contains(t, frame, "× Could not play Unfinished Sympathy Unfini… ─╮")
	assert.Contains(t, frame, ask.LogBody)
}

// TestPlayFailureToastWhileSkipping covers a play whose entries fail to open one after another. The
// controller reports these failures in the state rather than in the play's answer. The toast names
// the chosen entry, which failed first. It shows once while the error grows with the entries tried
// after it.
func TestPlayFailureToastWhileSkipping(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)
	first := &queue.PlayError{Err: errRefused, Op: "open", Title: "Angel", ID: 1}
	second := &queue.PlayError{Err: errRefused, Op: "open", Title: "Risingson", ID: 2}

	st := designtest.QueueState()
	st.Loading, st.Status, st.Err = true, playback.StatusPlaying, first
	m.Update(live.StateMsg(st))

	st.Err = errors.Join(first, second)
	m.Update(live.StateMsg(st))

	st.Loading, st.Status = false, playback.StatusStopped
	m.Update(live.StateMsg(st))

	assert.Equal(t, []string{ask.PlayTitle + " Angel"}, titlesOf(&m.view.toasts))
}

// TestSignInToasts covers the warnings for the servers that need signing in to. Init warns of those
// that need it from the start, a Plex server as not linked and any other by its name. A server that
// comes to need it later is warned of once.
func TestSignInToasts(t *testing.T) {
	t.Parallel()

	m, _ := browsingModel(t, listingBrowser("local", 5, 5), listingBrowser("server:1", 5, 5),
		listingBrowser("server:2", 5, 5))

	editSource(m, 1, func(src *source.Connection) { src.Status, src.Kind = source.StatusSignIn, accounts.KindPlex })
	editSource(m, 2, func(src *source.Connection) { src.Kind = accounts.KindSubsonic })
	m.listSources()

	require.NotNil(t, m.Init(), "the warnings have timers")
	assert.Equal(t, []string{toast.PlexTitle}, titlesOf(&m.view.toasts))

	_, gen := m.lineup.Generation()

	_, cmd := m.Update(tracksMsg{
		loadErr: fmt.Errorf("load album: %w", source.ErrSignIn), playErr: nil, key: "server:2", gen: gen,
	})
	assert.NotNil(t, cmd, "the new warning has a timer")
	assert.Equal(t, []string{toast.PlexTitle, ask.AlbumTitle, "server 2" + toast.SignInSuffix}, titlesOf(&m.view.toasts))

	_, cmd = m.Update(tracksMsg{
		loadErr: fmt.Errorf("load album: %w", source.ErrSignIn), playErr: nil, key: "server:2", gen: gen,
	})
	assert.Nil(t, cmd, "a server that still needs signing in to is not warned of again")
}
