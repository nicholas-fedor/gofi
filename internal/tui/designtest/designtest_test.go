// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"os"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestDir covers the boards' directory being found beside the package, wherever the test runs.
func TestDir(t *testing.T) {
	t.Parallel()

	info, err := os.Stat(Dir(t))
	require.NoError(t, err)
	assert.True(t, info.IsDir())
}

// TestFrame covers a board's rows being read without the newline after the last one.
func TestFrame(t *testing.T) {
	t.Parallel()

	rows := Frame(t, QueueBoard)

	require.Len(t, rows, 36)
	assert.Len(t, []rune(rows[0]), 120)
	assert.NotEmpty(t, rows[len(rows)-1])
}

// TestRegion covers cutting a region from a board by cells. A box-drawing character counts as one
// cell, whatever its length in bytes.
func TestRegion(t *testing.T) {
	t.Parallel()

	area := layout.Rect{Col: 24, Row: 1, Width: 96, Height: 2}
	region := Region(t, QueueBoard, &area)

	require.Len(t, region, 2)
	assert.Len(t, []rune(region[0]), 96)
	assert.Equal(t, "╭─ Queue", string([]rune(region[0])[:8]))
}

// TestMinSec covers a length built from minutes and seconds.
func TestMinSec(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 6*time.Minute+5*time.Second, MinSec(6, 5))
}

// TestPalette covers the palette being the gofi dark theme's.
func TestPalette(t *testing.T) {
	t.Parallel()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	pal := Palette(t)
	assert.Equal(t, themes[0].Name, pal.Theme.Name)
}

// TestLocate covers finding a text on rows of plain text. It is the first place the text shows,
// with its column counted past wide cells before it on its row. A text that does not show is not
// found.
func TestLocate(t *testing.T) {
	t.Parallel()

	rows := []string{"Cancel", "界 Save Save", "Save"}

	col, row, found := Locate(rows, "Save")
	require.True(t, found)
	assert.Equal(t, 3, col, "the wide cell before the text counts twice")
	assert.Equal(t, 1, row, "the first row the text shows on")

	_, _, found = Locate(rows, "Done")
	assert.False(t, found)
}

// TestZoneAt covers reading the tag of the zone under a text. The text that shows twice reads the
// zone under its first place, though its second shows in no zone. A text in no zone reads as none.
func TestZoneAt(t *testing.T) {
	t.Parallel()

	cv := canvas.New(20, 3, canvas.Style{})
	cv.Text(0, 1, "界 Save", canvas.Style{}, 20)
	cv.Mark(3, 1, 4, 1, "save")
	cv.Text(0, 2, "Save Cancel", canvas.Style{}, 20)

	tag, ok := ZoneAt(t, cv, "Save")
	require.True(t, ok, "the first Save is in a zone")
	assert.Equal(t, "save", tag)

	tag, ok = ZoneAt(t, cv, "Cancel")
	assert.False(t, ok)
	assert.Nil(t, tag)
}

// TestCommands covers the commands of a batch and a sequence, which are a copy, and a message that is
// neither.
func TestCommands(t *testing.T) {
	t.Parallel()

	quit := func() tea.Msg { return tea.QuitMsg{} }

	for name, msg := range map[string]tea.Msg{
		"batch": tea.Batch(quit, quit)(), "sequence": tea.Sequence(quit, quit)(),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cmds, ok := Commands(msg)
			require.True(t, ok)
			require.Len(t, cmds, 2)

			cmds[0] = nil

			again, _ := Commands(msg)
			assert.NotNil(t, again[0], "the message keeps its commands")
		})
	}

	for _, msg := range []tea.Msg{nil, "text", tea.QuitMsg{}} {
		cmds, ok := Commands(msg)
		assert.False(t, ok)
		assert.Nil(t, cmds)
	}
}

// TestRunCmds covers RunCmds returning the message of a command, the messages of a nested batch or
// sequence in order without the nil ones, and nothing for a nil command.
func TestRunCmds(t *testing.T) {
	t.Parallel()

	// deliver returns a command that delivers a message.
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
		{
			name: "sequence in a batch",
			cmd:  tea.Batch(deliver("one"), tea.Sequence(deliver("two"), deliver("three"))),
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

// TestStarted covers a command that runs from the moment it is started, whenever its message is read, and
// nothing for a nil command.
func TestStarted(t *testing.T) {
	t.Parallel()

	t.Run("nil command", func(t *testing.T) {
		t.Parallel()

		assert.Nil(t, Started(nil))
	})

	t.Run("runs before its message is read", func(t *testing.T) {
		t.Parallel()

		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			cmd := Started(func() tea.Msg {
				time.Sleep(2 * time.Second)

				return time.Since(start)
			})

			time.Sleep(time.Second)
			assert.Equal(t, 2*time.Second, cmd(), "the second before the read counts")
		})
	})
}

// TestVolumeNear covers the volume matcher.
//
// It takes the volume a step down from the boards' volume, which misses 0.67 by a rounding, and the
// exact volume. It refuses a volume twice the allowed rounding away and one a step away.
func TestVolumeNear(t *testing.T) {
	t.Parallel()

	near := VolumeNear(0.67)
	stepDown := playback.VolumeTarget(BoardVolume, -0.05)
	require.NotEqual(t, 0.67, stepDown, "the step down misses 0.67 by a rounding")

	tests := []struct {
		name string
		got  float64
		want bool
	}{
		{name: "rounded", got: stepDown, want: true},
		{name: "exact", got: 0.67, want: true},
		{name: "past the rounding", got: 0.67 + 2*volumeRounding, want: false},
		{name: "a step away", got: BoardVolume, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, diffs := mock.Arguments{near}.Diff([]any{tt.got})
			assert.Equal(t, tt.want, diffs == 0)
		})
	}
}
