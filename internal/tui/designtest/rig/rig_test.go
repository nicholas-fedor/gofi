// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"fmt"
	"os"
	"runtime"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// TestMain points the home and XDG directories at a temporary directory, since every rig opens a
// session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// unsettledMsg is a message the TUI does nothing with.
type unsettledMsg struct{}

// failing is a test that records the failures it is told of. FailNow ends the goroutine that
// calls it, as it does for a test, so a test can check that a rig fails.
type failing struct {
	testing.TB

	// failures are the failures it was told of.
	failures []string
}

// Errorf records a failure.
//
// Parameters:
//   - format: the failure's format.
//   - args: the values the format takes.
func (f *failing) Errorf(format string, args ...any) {
	f.failures = append(f.failures, fmt.Sprintf(format, args...))
}

// FailNow ends the goroutine that calls it.
func (f *failing) FailNow() {
	runtime.Goexit()
}

// miniRig returns a rig at the 37x12 mini player board's size, playing the design state. It is
// called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Rig: the rig.
func miniRig(t *testing.T) *Rig {
	t.Helper()

	r := New(t, &Config{})
	r.Size(37, 12)
	r.Send(live.StateMsg(designtest.State()))

	return r
}

// TestBoard covers a rig drawing a design board byte for byte: the 37x12 mini player over the
// design state, through the whole TUI.
func TestBoard(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := miniRig(t)

		assert.Equal(t, designtest.Frame(t, "mini-37x12.txt"), r.Lines())
	})
}

// TestPress covers keys driving the TUI: the help key opens the help overlay over the frame and
// closes it again, and the space key asks the controller to play or pause.
func TestPress(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := New(t, &Config{})
		r.Size(120, 36)
		r.Send(live.StateMsg(designtest.HistoryState()))

		require.NotContains(t, r.Frame(), "Keyboard shortcuts")

		r.Press(keymap.Help)
		assert.Contains(t, r.Frame(), "Keyboard shortcuts")

		r.Press(keymap.Help)
		assert.NotContains(t, r.Frame(), "Keyboard shortcuts")

		r.Ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()
		r.Press(keymap.Space)
	})
}

// TestClick covers clicks timed by the bubble's clock. Two clicks on an entry of the mini player's
// up next list with no sleep between them pair as a double-click, which plays the entry. Two
// clicks a second apart do not.
func TestClick(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := miniRig(t)
		st := designtest.State()
		col, row := r.Cell("Black Milk")

		r.Click(col, row)
		time.Sleep(time.Second)
		r.Click(col, row)

		r.Ctrl.AssertNotCalled(t, "Jump", mock.Anything, mock.Anything)

		r.Ctrl.EXPECT().Jump(mock.Anything, st.Queue[2].ID).Return(nil).Once()
		r.Click(col, row)
	})
}

// TestRows covers the frame read with its styles. The title of the focused main panel shows in
// the accent and the sidebar's title in the muted text, each over its panel's ground. The open
// view's row of the sidebar shows as selected. Tab moves the focus to the sidebar, and the two
// titles trade their colors.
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

// TestCellStyle covers the frame's style read by cell. The top row holds the corners of the
// sidebar and of the main panel, which draw the same character. The main panel's corner shows in
// the focused border over its ground. The sidebar's shows in the plain border over its own. Tab
// moves the focus to the sidebar, and the two corners trade their colors.
func TestCellStyle(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		pal := designtest.Palette(t)
		border := func(fg, bg theme.Token) string { return designtest.SGR(pal.Style(fg, bg, false)) }

		r := New(t, &Config{})
		r.Size(120, 36)

		mainCol, top := r.Cell("╭─ Albums")
		row := r.Rows()[top]

		assert.Equal(t, border(theme.Border, theme.Surface), designtest.CellStyle(t, row, 0))
		assert.Equal(t, border(theme.BorderFocus, theme.Background), designtest.CellStyle(t, row, mainCol))

		r.Press(keymap.NextFocus)

		row = r.Rows()[top]
		assert.Equal(t, border(theme.BorderFocus, theme.Surface), designtest.CellStyle(t, row, 0))
		assert.Equal(t, border(theme.Border, theme.Background), designtest.CellStyle(t, row, mainCol))
	})
}

// TestRunBound covers commands that never settle failing the test at once: a run that hands the
// TUI more than 1,000 messages fails and names the type of the last one.
func TestRunBound(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := New(t, &Config{})
		failed := &failing{TB: t, failures: nil}
		r.tb = failed

		endless := make([]tea.Cmd, runMessages+1)
		for i := range endless {
			endless[i] = func() tea.Msg { return unsettledMsg{} }
		}

		done := make(chan struct{})

		go func() {
			defer close(done)

			r.Run(tea.Batch(endless...))
		}()

		<-done

		require.Len(t, failed.failures, 1)
		assert.Contains(t, failed.failures[0], "1001 messages")
		assert.Contains(t, failed.failures[0], "rig.unsettledMsg")
	})
}

// TestRunWritten covers what the commands of a run write to the terminal.
//
// The text of each raw write comes back in the order the commands of a batch deliver them. A run
// that writes nothing returns "", and so do no command at all and a message that starts none.
func TestRunWritten(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := New(t, &Config{})

		assert.Equal(t, "ab", r.Run(tea.Batch(tea.Raw("a"), nil, tea.Raw("b"))))
		assert.Empty(t, r.Run(func() tea.Msg { return unsettledMsg{} }))
		assert.Empty(t, r.Run(nil))
		assert.Empty(t, r.Send(unsettledMsg{}))
	})
}

// TestRunRawNotText covers a raw write that holds no text failing the test and naming its type.
func TestRunRawNotText(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := New(t, &Config{})
		failed := &failing{TB: t, failures: nil}
		r.tb = failed

		done := make(chan struct{})

		go func() {
			defer close(done)

			r.Run(tea.Raw(42))
		}()

		<-done

		require.Len(t, failed.failures, 1)
		assert.Contains(t, failed.failures[0], "not a int")
	})
}

// TestRunTimer covers a command that waits on a timer: an 8 second tick delivers its message once
// the bubble's clock has moved 8 seconds, and Run returns with no real wait.
func TestRunTimer(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := New(t, &Config{})
		start, delivered := time.Now(), false

		r.Run(tea.Tick(8*time.Second, func(time.Time) tea.Msg {
			delivered = true

			return unsettledMsg{}
		}))

		assert.True(t, delivered)
		assert.Equal(t, 8*time.Second, time.Since(start))
	})
}

// TestHoldTimers covers a rig that holds timers.
//
// An info toast stays up with no time passing, where a rig that runs its timers sees it leave
// after its 4 seconds.
func TestHoldTimers(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		saved := ask.ToastMsg{Err: nil, Title: "Saved", Body: "the body", Kind: ask.Info}

		held := New(t, &Config{HoldTimers: true})
		held.Size(120, 36)

		start := time.Now()

		held.Send(saved)
		assert.Equal(t, []Toast{{Title: "Saved", Body: "the body"}}, held.Toasts())
		assert.Zero(t, time.Since(start))

		run := New(t, &Config{})
		run.Size(120, 36)
		run.Send(saved)
		assert.Empty(t, run.Toasts())
	})
}

// TestStart covers the command the TUI starts with: it counts the local files from one row of
// their albums and asks no server for anything.
func TestStart(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files, server := ListingBrowser(source.LocalKey, 10, 10), ListingBrowser("server:1", 10, 10)

		r := New(t, &Config{Sources: Over(files, server)})
		r.Start()

		assert.Equal(t, []catalog.AlbumQuery{{Artist: "", Offset: 0, Limit: 1, Sort: catalog.SortAdded}}, files.Queries)
		assert.Empty(t, server.Queries)
	})
}

// TestUpdate covers handing the TUI a message without running what it starts: a key that asks the
// controller returns the call as a command, which asks only once the test runs it.
func TestUpdate(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := miniRig(t)

		cmd := r.Update(r.Key(keymap.Space))
		require.NotNil(t, cmd)
		r.Ctrl.AssertNotCalled(t, "Toggle", mock.Anything)

		r.Ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()
		r.Run(cmd)
	})
}

// TestPut covers a source put in the registry reaching the TUI, as the running program hands it
// the registry's listing: a server renamed shows by its new name in the sidebar.
func TestPut(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		local, server := ListingBrowser(source.LocalKey, 5, 5), ListingBrowser("server:1", 5, 5)
		srcs := Over(local, server)

		r := New(t, &Config{Sources: srcs})
		r.Size(120, 36)

		frame := r.Frame()
		require.Contains(t, frame, "server 1")

		renamed := srcs[1]
		renamed.Name = "Zed"
		r.Put(&renamed)

		frame = r.Frame()
		assert.Contains(t, frame, "Zed")
		assert.NotContains(t, frame, "server 1")
	})
}

// TestNewOptions covers the settings and options a rig builds the TUI with:
//   - ui.mouse off leaves the mouse to the terminal.
//   - The window title names gofi while nothing plays.
//   - The keeper the options hand over reads the themes directory again for a theme the TUI does
//     not know.
func TestNewOptions(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		keeper := &ThemeKeeper{}

		r := New(t, &Config{
			Settings: map[string]string{"ui.mouse": "false"},
			Options:  func(opts *tui.Options) { opts.ThemeFiles = keeper },
		})
		r.Size(37, 12)

		assert.Equal(t, tea.MouseModeNone, r.View().MouseMode)
		assert.Equal(t, "gofi", r.View().WindowTitle)

		r.Send(live.SettingsMsg{Pick: theme.Pick{Name: "unknown", Mode: theme.ModeDark}})
		assert.Equal(t, 1, keeper.Loads)
	})
}

// TestSize covers the first window size loading the active source's first page, and ctrl+r
// emptying a source's cache.
func TestSize(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files := &RefreshingBrowser{AlbumsBrowser: ListingBrowser(source.LocalKey, 200, 200), Refreshes: 0}

		r := New(t, &Config{Sources: Over(files)})
		assert.Empty(t, files.Queries, "nothing loads before the window size")

		r.Size(120, 36)
		assert.Equal(t, []int{0}, files.Offsets())

		r.Press(keymap.Refresh)
		assert.Equal(t, 1, files.Refreshes)
	})
}
