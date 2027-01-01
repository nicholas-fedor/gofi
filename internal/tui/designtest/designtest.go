// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// boardsDir is the directory of the board exports, relative to the module's root.
const boardsDir = "internal/tui/testdata/design"

// volumeRounding is how far a volume [VolumeNear] matches may lie from the one it wants.
const volumeRounding = 1e-9

// Dir returns the directory the design boards are exported to.
//
// That is internal/tui/testdata/design under the module's root, which it finds by walking up from
// the test's working directory to go.mod. A test in any package of the module then reads the same
// boards, whether it was built with -trimpath or not.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - string: the directory.
func Dir(t *testing.T) string {
	t.Helper()

	dir, err := os.Getwd()
	require.NoError(t, err)

	for {
		_, statErr := os.Stat(filepath.Join(dir, "go.mod"))
		if statErr == nil {
			return filepath.Join(dir, filepath.FromSlash(boardsDir))
		}

		parent := filepath.Dir(dir)
		require.NotEqual(t, dir, parent, "find the module's go.mod")

		dir = parent
	}
}

// Frame returns the rows of a design board's frame, one string per row.
//
// Parameters:
//   - t: the test.
//   - file: the file name of the frame, such as queue-120x36.txt.
//
// Returns:
//   - []string: the rows.
func Frame(t *testing.T, file string) []string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(Dir(t), file))
	require.NoError(t, err)

	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// MinSec builds a duration from minutes and seconds.
//
// Parameters:
//   - minutes: the whole minutes.
//   - seconds: the seconds past them.
//
// Returns:
//   - [time.Duration]: the duration.
func MinSec(minutes, seconds int) time.Duration {
	return time.Duration(minutes)*time.Minute + time.Duration(seconds)*time.Second
}

// Palette returns the palette of the first built-in theme, gofi dark, which the boards are drawn
// in.
//
// Parameters:
//   - tb: the test.
//
// Returns:
//   - *style.Palette: the palette.
func Palette(tb testing.TB) *style.Palette {
	tb.Helper()

	themes, err := theme.Builtin()
	require.NoError(tb, err)

	pal := style.New(themes[0])

	return &pal
}

// Region returns the cells of a design board's frame that fall in area, one string per row, for the
// tests that draw one panel of a board alone.
//
// Parameters:
//   - t: the test.
//   - file: the file name of the frame.
//   - area: the cells to cut.
//
// Returns:
//   - []string: the rows of the region.
func Region(t *testing.T, file string, area *layout.Rect) []string {
	t.Helper()

	lines := Frame(t, file)
	require.GreaterOrEqual(t, len(lines), area.Row+area.Height)

	region := make([]string, 0, area.Height)
	for _, line := range lines[area.Row : area.Row+area.Height] {
		cells := []rune(line)
		require.GreaterOrEqual(t, len(cells), area.Col+area.Width)

		region = append(region, string(cells[area.Col:area.Col+area.Width]))
	}

	return region
}

// Locate returns where text first shows on rows of plain text, reading the rows top down and each
// row left to right.
//
// Parameters:
//   - rows: the rows, such as a frame's lines or a terminal's screen.
//   - text: the text.
//
// Returns:
//   - col: the column of the text's first cell, counting wide cells as wide.
//   - row: its row.
//   - found: whether the text shows.
//
//nolint:nonamedreturns // Same-type returns need names.
func Locate(rows []string, text string) (col, row int, found bool) {
	for at, line := range rows {
		if before, _, ok := strings.Cut(line, text); ok {
			return canvas.Width(before), at, true
		}
	}

	return 0, 0, false
}

// Slashes returns a text the TUI shows with the backslashes of Windows paths as slashes, which is how
// the boards draw a path. Both take one cell.
//
// Parameters:
//   - text: the text, such as a frame or a row of one.
//
// Returns:
//   - string: the text, which is unchanged where a slash separates a path.
func Slashes(text string) string {
	return strings.ReplaceAll(text, string(filepath.Separator), "/")
}

// ZoneAt returns the tag of the zone under the first cell of the first place text shows on a
// canvas.
//
// It fails the test when the text does not show.
//
// Parameters:
//   - tb: the test.
//   - cv: the canvas, such as a view drawn alone or the TUI's frame.
//   - text: the text.
//
// Returns:
//   - any: the zone's tag, or nil when the cell is in no zone.
//   - bool: whether the cell is in a zone.
func ZoneAt(tb testing.TB, cv *canvas.Canvas, text string) (any, bool) {
	tb.Helper()

	plain := Slashes(cv.Plain())

	col, row, found := Locate(strings.Split(plain, "\n"), text)
	require.True(tb, found, "%q is not on the canvas\n%s", text, plain)

	zone, marked := cv.Zones().At(col, row)

	return zone.Tag, marked
}

// Commands returns the commands of a batch or a sequence, which the program runs itself.
//
// Parameters:
//   - msg: the message a command delivered.
//
// Returns:
//   - []tea.Cmd: the commands, in order.
//   - bool: whether the message is a batch or a sequence.
func Commands(msg tea.Msg) ([]tea.Cmd, bool) {
	// The type of a sequence is unexported, and like a batch it is a slice of commands.
	cmds, list := reflect.ValueOf(msg), reflect.TypeFor[[]tea.Cmd]()
	if !cmds.IsValid() || !cmds.CanConvert(list) {
		return nil, false
	}

	each, ok := reflect.TypeAssert[[]tea.Cmd](cmds.Convert(list))

	return slices.Clone(each), ok
}

// RunCmds runs a command and each command of a batch or a sequence, and returns the messages they
// deliver.
//
// It leaves out nil messages, and does not run the commands a message leads to. A test hands each
// message to the part under test itself.
//
// Parameters:
//   - cmd: the command, or nil.
//
// Returns:
//   - []tea.Msg: the messages, in the order of their commands.
func RunCmds(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}

	msg := cmd()
	if cmds, ok := Commands(msg); ok {
		var msgs []tea.Msg

		for _, each := range cmds {
			msgs = append(msgs, RunCmds(each)...)
		}

		return msgs
	}

	if msg == nil {
		return nil
	}

	return []tea.Msg{msg}
}

// Started runs a command at once on its own goroutine, as the program does, and returns a command that
// waits for its message.
//
// Timers started this way run side by side.
//
// Parameters:
//   - cmd: the command, or nil.
//
// Returns:
//   - tea.Cmd: the command that returns the message once, or nil for no command.
func Started(cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}

	delivered := make(chan tea.Msg, 1)

	go func() { delivered <- cmd() }()

	return func() tea.Msg { return <-delivered }
}

// VolumeNear matches a volume argument of a mock call within 1e-9 of want.
//
// The TUI adds and subtracts volume steps, so a volume it sets can miss the exact value by a
// floating-point rounding.
//
// Parameters:
//   - want: the expected volume.
//
// Returns:
//   - any: a mock argument matcher.
func VolumeNear(want float64) any {
	return mock.MatchedBy(func(v float64) bool { return math.Abs(v-want) < volumeRounding })
}
