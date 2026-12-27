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
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/query"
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

// failing is a test that records the failures it is told of. FailNow ends the goroutine that calls
// it, so a test can check that a rig fails.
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

// TestBoard covers a rig drawing a design board byte for byte, the 37x12 mini player over the
// design state, through the whole TUI.
func TestBoard(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := miniRig(t)

		assert.Equal(t, designtest.Frame(t, "mini-37x12.txt"), r.Lines())
	})
}

// TestCellStyle covers the frame's style read by cell.
//
// The top row has the corners of the sidebar and of the main panel, which draw the same character.
// The main panel's is in the focused border over its ground, and the sidebar's in the plain border
// over its own. Tab moves the focus to the sidebar, and the two corners trade their colors.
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

// TestRunBound covers commands that never settle failing the test at once, after more than 1,000
// messages to the TUI, with the type of the last one named.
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

// TestRunSequence covers the order of a sequence's commands. A sequence or a batch inside it is done before
// its next command. While timers are held, the rest of a sequence does not run after a command that waits,
// and the other commands of a batch do.
func TestRunSequence(t *testing.T) {
	t.Parallel()

	// wait waits on a timer of the bubble it runs in.
	wait := func() tea.Msg {
		time.Sleep(time.Second)

		return unsettledMsg{}
	}

	// tests maps each case to the command, and what it writes with the timers run and held.
	tests := map[string]struct {
		cmd       tea.Cmd
		run, held string
	}{
		"sequence inside": {
			cmd: tea.Sequence(tea.Sequence(tea.Raw("a"), tea.Raw("b")), tea.Raw("c")), run: "abc", held: "abc",
		},
		"batch inside": {
			cmd: tea.Sequence(tea.Batch(tea.Raw("a"), tea.Raw("b")), tea.Raw("c")), run: "abc", held: "abc",
		},
		"wait in a sequence": {
			cmd: tea.Batch(tea.Sequence(tea.Raw("a"), wait, tea.Raw("b")), tea.Raw("c")), run: "abc", held: "ac",
		},
		"wait in a batch inside": {
			cmd: tea.Sequence(tea.Batch(wait, tea.Raw("a")), tea.Raw("b")), run: "ab", held: "a",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				assert.Equal(t, tt.run, New(t, &Config{}).Run(tt.cmd))
				assert.Equal(t, tt.held, New(t, &Config{HoldTimers: true}).Run(tt.cmd), "timers held")
			})
		})
	}
}

// TestRunRawValue covers a raw write of a value that is no text, for which the rig writes what the
// value prints as.
func TestRunRawValue(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := New(t, &Config{})

		assert.Equal(t, "42", r.Run(tea.Raw(42)))
	})
}

// TestRunTimer covers a command that waits on a timer. An 8 second tick delivers its message once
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
// An info toast stays up with no time passing, where a rig that runs its timers sees it leave after
// its 4 seconds.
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

// TestHoldTimersLater covers a rig that starts to hold timers once it runs.
//
// A toast shown before leaves as its timer ends, and one shown after stays up with no time passing.
func TestHoldTimersLater(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := New(t, &Config{})
		r.Size(120, 36)
		r.Send(ask.ToastMsg{Err: nil, Title: "Before", Body: "the body", Kind: ask.Info})
		require.Empty(t, r.Toasts())

		r.HoldTimers()

		start := time.Now()

		r.Send(ask.ToastMsg{Err: nil, Title: "After", Body: "the body", Kind: ask.Info})
		assert.Equal(t, []Toast{{Title: "After", Body: "the body"}}, r.Toasts())
		assert.Zero(t, time.Since(start))
	})
}

// TestStart covers the command the TUI starts with, which counts the local files from one row of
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

// TestUpdate covers handing the TUI a message without running what it starts. A key that calls the
// controller returns the call as a command, and the controller is called only once the test runs
// the command.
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

// TestSize covers the first window size loading the active source's first page, and ctrl+r emptying
// a source's cache.
func TestSize(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files := &refreshingBrowser{AlbumsBrowser: ListingBrowser(source.LocalKey, 200, 200), Refreshes: 0}

		r := New(t, &Config{Sources: Over(files)})
		assert.Empty(t, files.Queries, "nothing loads before the window size")

		r.Size(120, 36)
		assert.Equal(t, []int{0}, files.Offsets())

		r.Press(keymap.Refresh)
		assert.Equal(t, 1, files.Refreshes)
	})
}

// TestInit covers the command the TUI starts with, over no sources so it counts nothing.
//
// With the auto appearance the command requests the terminal's background. With a forced
// appearance it requests only the terminal's cell size and whether the terminal reports the
// pointer in pixels.
func TestInit(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		none := []source.Connection{}
		auto := New(t, &Config{Settings: map[string]string{settings.AppearanceKey: "auto"}, Options: nil, Sources: none})
		assert.NotNil(t, auto.Screen().Init())

		dark := New(t, &Config{Settings: nil, Options: nil, Sources: none})
		probe := graphics.CellQuery + ansi.RequestModeMouseExtSgrPixel
		assert.Equal(t, designtest.RunCmds(query.Terminal(probe)),
			designtest.RunCmds(dark.Screen().Init()))
	})
}

// TestRedraw covers the frame drawn anew matching the frame the TUI shows, with the mouse on and
// off.
func TestRedraw(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		for _, mouse := range []string{"true", "false"} {
			r := New(t, &Config{Settings: map[string]string{settings.MouseKey: mouse}, Options: nil, Sources: nil})
			r.Size(120, 36)

			assert.Equal(t, r.Screen().View().Content, r.Screen().Frame().Render(), "ui.mouse %s", mouse)
		}
	})
}

// TestCanvas covers the canvas drawn anew holding the frame the TUI shows, cell for cell.
func TestCanvas(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := New(t, &Config{})
		r.Size(120, 36)

		cv := r.Screen().Frame()

		assert.Equal(t, r.Frame(), cv.Plain())
		assert.Equal(t, r.Screen().View().Content, cv.Render())
	})
}

// TestScreen covers the root model the rig hands out being the one the TUI runs.
func TestScreen(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := New(t, &Config{Settings: nil, Options: nil, Sources: nil})
		r.Size(120, 36)

		assert.Same(t, r.model.Model, r.Screen())
		assert.NotEmpty(t, r.Screen().View().Content)
	})
}

// TestReattach covers the TUI showing the same frame after a reattach, which forgets only what
// belonged to the terminal before.
func TestReattach(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := New(t, &Config{Settings: nil, Options: nil, Sources: nil})
		r.Size(120, 36)

		before := r.Frame()

		r.Screen().Reattach()
		assert.Equal(t, before, r.Frame())
	})
}

// TestFarewell covers what the TUI writes as it quits.
//
// A TUI drawing in kitty graphics uploads the pictures of the player's shuffle and repeat icons,
// and its farewell deletes them once. A TUI that draws in half blocks has uploaded no picture and
// writes nothing.
func TestFarewell(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		kitty := New(t, &Config{Settings: map[string]string{settings.CoverArtKey: "kitty"}})
		kitty.Update(tea.EnvMsg{})
		kitty.Update(uv.PrimaryDeviceAttributesEvent{62})
		kitty.Send(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
		kitty.Size(120, 36)

		assert.Contains(t, kitty.Screen().Farewell(), "a=d")
		assert.Empty(t, kitty.Screen().Farewell(), "every image is deleted once")

		blocks := New(t, &Config{Settings: map[string]string{settings.CoverArtKey: "blocks"}})
		blocks.Send(tea.EnvMsg{})
		blocks.Send(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
		blocks.Size(120, 36)

		assert.Empty(t, blocks.Screen().Farewell())
	})
}
