// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package toast_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/motion"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// Toast stack geometry on the notifications board, which every full layout at 120x36 shares.
const (
	// boardStackTop is the canvas row of the stack's first toast on the board.
	boardStackTop = 19
	// boardStackRows is how many rows the board's stack of three three-row toasts takes.
	boardStackRows = 9
	// boardStackCol is the canvas column of the stack's left gutter on the board.
	boardStackCol = 67
	// boardStackCells is how many columns the board's stack takes, a toast's 50 cells and a gutter on
	// either side.
	boardStackCells = 52
)

// boardMainPanel is the main panel of the full layout at 120x36, where the board's stack sits.
var boardMainPanel = layout.Rect{Col: 24, Row: 1, Width: 96, Height: 29}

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
	return ansi.Cut(row, col, col+width)
}

// titlesOf returns the titles of the toasts the rig's frame shows, oldest first.
//
// The stack shows its oldest toast at the top.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - []string: the titles, or nil when no toast shows.
func titlesOf(r *rig.Rig) []string {
	shown := r.Toasts()
	if len(shown) == 0 {
		return nil
	}

	out := make([]string, 0, len(shown))
	for _, each := range shown {
		out = append(out, each.Title)
	}

	return out
}

// TestToastsPanelRegion covers the stack drawn into a canvas the size of the board's main panel.
//
// The stack's cells match the board, and every other cell is left alone.
func TestToastsPanelRegion(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	panel := layout.Rect{Col: 0, Row: 0, Width: boardMainPanel.Width, Height: boardMainPanel.Height}
	cv := dotted(panel.Width, panel.Height, pal)

	// The stack the notifications board shows: the audio device error, the Plex warning and the
	// scrobble info, oldest first.
	var stack toast.Stack

	stack.Push(ask.Error, "Audio device unavailable", "ALSA: device busy · run gofi doctor")
	stack.Push(ask.Warning, "Plex not linked", "Open Sources to sign in")
	stack.Push(ask.Info, "3 scrobbles queued", "Sent when Last.fm is reachable")

	stack.Draw(cv, &panel, pal)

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

// TestToastsInModel covers the failures the TUI shows as toasts.
//
// A refused controller call shows a toast. A new playback error shows once, even when a second
// snapshot has the same error. The test also covers the toast's timer leaving an info toast. Last,
// esc dismisses the stack before it reaches the view under it.
func TestToastsInModel(t *testing.T) {
	t.Parallel()

	// ffmpegTitle is the title of the toast for a track that needs ffmpeg, from the toast boards.
	const ffmpegTitle = "ffmpeg not installed"

	synctest.Test(t, func(t *testing.T) {
		r := fullRig(t)

		assert.Nil(t, delivered(r.Update(r.Key(panelview.TabQueue.Key()))))

		cmd := r.Update(ask.CallFailedMsg{Err: errRefused})
		assert.Nil(t, cmd, "an error toast has no timer")
		assert.Equal(t, []string{ask.PlayTitle}, titlesOf(r))

		st := designtest.QueueState()
		st.Err = fmt.Errorf("play %q: %w", "Angel", decode.ErrNeedsFFmpeg)

		r.Update(live.StateMsg(st))
		r.Update(live.StateMsg(st))
		assert.Equal(t, []string{ask.PlayTitle, ffmpegTitle}, titlesOf(r), "one toast per new error")

		timer := r.Update(queuedReport(st.Current, true, 3))
		require.NotNil(t, timer)
		require.Equal(t, []string{ask.PlayTitle, ffmpegTitle, "3 scrobbles queued"}, titlesOf(r))
		r.Update(toast.TickMsg{At: time.Now().Add(time.Minute)})
		assert.Equal(t, []string{ask.PlayTitle, ffmpegTitle}, titlesOf(r), "the info toast left")

		r.Press(keymap.Esc)
		assert.Empty(t, titlesOf(r))
		assert.Contains(t, r.Frame(), "╭─ Queue",
			"esc dismissed the toasts rather than leave the view")
	})
}

// TestToastSlidesInModel covers a toast sliding in once ui.motion turns on. Each frame returns the
// command for the next while the toast slides, and none once it is in, whether the terminal has
// focus or not.
// Turning motion off shows the next toast at once.
func TestToastSlidesInModel(t *testing.T) {
	t.Parallel()

	// title is the toast's title.
	const title = "Saved"

	synctest.Test(t, func(t *testing.T) {
		r := fullRig(t)
		r.HoldTimers()
		r.Send(motion.SettingMsg{On: true})

		frame := r.Update(ask.ToastMsg{Err: nil, Title: title, Body: "the body", Kind: ask.Info})
		require.NotNil(t, frame)
		assert.Empty(t, r.Toasts(), "the toast starts out of sight")

		// The pending frame arrives 50 ms into the slide.
		time.Sleep(50 * time.Millisecond)
		r.Send(tea.BlurMsg{})
		require.NotNil(t, r.Update(motion.FrameMsg{}), "the slide asks for another frame")
		assert.Contains(t, r.Frame(), "╭─ i "+title, "the toast is sliding in")
		assert.Empty(t, r.Toasts(), "it is not in its place yet")

		time.Sleep(time.Second)
		r.Send(tea.FocusMsg{})
		assert.Nil(t, r.Update(motion.FrameMsg{}), "no frame is asked for once it is in")
		assert.Equal(t, []rig.Toast{{Title: title, Body: "the body"}}, r.Toasts())

		r.Send(motion.SettingMsg{On: false})
		r.Update(ask.ToastMsg{Err: nil, Title: "Copied", Body: "the text", Kind: ask.Info})
		assert.Len(t, r.Toasts(), 2, "with motion off, the next toast shows at once")
	})
}

// TestPlayFailureToastNamesEntry covers the toast of an entry that would not play.
//
// The title has the entry's name from its queue item, cut to the toast's width. The body still
// points at the log.
func TestPlayFailureToastNamesEntry(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := fullRig(t)
		st := designtest.QueueState()
		long := strings.Repeat("Unfinished Sympathy ", 4)
		st.Err = &queue.PlayError{Err: errRefused, Op: "open", Title: long, ID: 1}

		r.Update(live.StateMsg(st))

		titles := titlesOf(r)
		require.Equal(t, []string{"Could not play Unfinished Sympathy Unfini…"}, titles)

		frame := r.Frame()
		assert.Contains(t, frame, "× Could not play Unfinished Sympathy Unfini… ─╮")
		assert.Contains(t, frame, ask.FailureBody(nil))
	})
}

// TestPlayFailureToastWhileSkipping covers a play whose entries fail to open one after another.
//
// The controller reports these failures in the state rather than in the play's answer. The
// toast's title has the name of the chosen entry, which failed first. The toast shows once while
// the error grows with the entries tried after it.
func TestPlayFailureToastWhileSkipping(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := fullRig(t)
		first := &queue.PlayError{Err: errRefused, Op: "open", Title: "Angel", ID: 1}
		second := &queue.PlayError{Err: errRefused, Op: "open", Title: "Risingson", ID: 2}

		st := designtest.QueueState()
		st.Loading, st.Status, st.Err = true, playback.StatusPlaying, first
		r.Update(live.StateMsg(st))

		st.Err = errors.Join(first, second)
		r.Update(live.StateMsg(st))

		st.Loading, st.Status = false, playback.StatusStopped
		r.Update(live.StateMsg(st))

		assert.Equal(t, []string{ask.PlayTitle + " Angel"}, titlesOf(r))
	})
}

// TestSignInToasts covers the warnings for the servers that need signing in to. Init warns of those
// that need it from the start, a Plex server as not linked, as its kind's declaration of linking
// says, and any other by its name. A server that comes to need it later is warned of once.
func TestSignInToasts(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		srcs := rig.Over(rig.ListingBrowser("local", 5, 5), rig.ListingBrowser("server:1", 5, 5),
			signInTracks{rig.ListingBrowser("server:2", 5, 5)})
		srcs[1].Status, srcs[1].Kind = source.StatusSignIn, accounts.KindPlex
		srcs[2].Kind = accounts.KindSubsonic

		r := rig.New(t, &rig.Config{
			Settings: nil, Options: nil, Sources: srcs, HoldTimers: true, SignIn: &accountstest.Accounts{},
		})
		r.Size(120, 36)

		require.NotNil(t, r.Screen().Init(), "the warnings have timers")
		assert.Equal(t, []string{"Plex not linked"}, titlesOf(r))

		r.Send(panelview.ActivateSourceMsg{Key: srcs[2].Key, Step: 0})

		cmd := r.Update(r.Pressed(keymap.Add))
		assert.NotNil(t, cmd, "the new warning has a timer")
		assert.Equal(t, []string{"Plex not linked", ask.AlbumTitle, toast.SignInTitle("server 2")}, titlesOf(r))

		cmd = r.Update(r.Pressed(keymap.Add))
		assert.Nil(t, cmd, "a server that still needs signing in to is not warned of again")
	})
}
