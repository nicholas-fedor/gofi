// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package terminal

import (
	"context"
	"fmt"
	"image/color"
	"os"
	"strings"
	"time"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Cell is one screen cell with its style.
type Cell struct {
	// Fg is the foreground color, or nil for the terminal default.
	Fg color.Color
	// Bg is the background color, or nil for the terminal default.
	Bg color.Color
	// Text is the character in the cell, or "" for the right half of a wide character.
	Text string
	// Bold reports bold text.
	Bold bool
	// Faint reports faint text.
	Faint bool
	// Italic reports italic text.
	Italic bool
	// Reverse reports swapped colors.
	Reverse bool
	// Underline reports underlined text.
	Underline bool
}

// Screen reads.
const (
	// pollInterval is how often Wait checks the screen when no output arrives.
	pollInterval = 50 * time.Millisecond
	// fileMode is the mode of a screen snapshot.
	fileMode = 0o600
)

// Cell returns the cell at a column and row, counted from 0.
//
// Parameters:
//   - x: the column.
//   - y: the row.
//
// Returns:
//   - Cell: the cell.
//   - bool: false when the position is off the screen.
func (t *Term) Cell(x, y int) (Cell, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()

	cell := t.emu.CellAt(x, y)
	if cell == nil {
		return Cell{}, false
	}

	style := cell.Style

	return Cell{
		Fg:        style.Fg,
		Bg:        style.Bg,
		Text:      cell.Content,
		Bold:      style.Attrs&uv.AttrBold != 0,
		Faint:     style.Attrs&uv.AttrFaint != 0,
		Italic:    style.Attrs&uv.AttrItalic != 0,
		Reverse:   style.Attrs&uv.AttrReverse != 0,
		Underline: style.Underline != uv.UnderlineNone,
	}, true
}

// Output returns everything gofi wrote to the terminal since it started, without escape sequences. It
// holds what gofi printed outside the TUI too, such as a panic.
//
// Returns:
//   - string: the output.
func (t *Term) Output() string {
	t.mu.Lock()
	defer t.mu.Unlock()

	return ansi.Strip(string(t.output))
}

// Screen returns the rows of the screen as plain text, without trailing spaces. A wide character
// takes one rune in its row and two columns on the screen.
//
// Returns:
//   - []string: one string per row.
func (t *Term) Screen() []string {
	t.mu.Lock()
	defer t.mu.Unlock()

	return screenLines(t.emu)
}

// Settle waits until gofi has drawn nothing for the quiet time. The screen then shows the
// outcome of the last input rather than a frame on the way to it.
//
// Parameters:
//   - ctx: bounds the wait.
//   - quiet: how long the output must pause.
//
// Returns:
//   - error: ctx's error when the output never pauses.
func (t *Term) Settle(ctx context.Context, quiet time.Duration) error {
	timer := time.NewTimer(quiet)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for the screen to settle: %w", ctx.Err())
		case <-t.changed:
			timer.Reset(quiet)
		case <-t.exited:
			return nil
		case <-timer.C:
			return nil
		}
	}
}

// Size returns the terminal size.
//
// Returns:
//   - width: the width in cells.
//   - height: the height in cells.
//
//nolint:nonamedreturns // Same-type returns need names.
func (t *Term) Size() (width, height int) {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.emu.Width(), t.emu.Height()
}

// Snapshot writes the screen as text to a file.
//
// Parameters:
//   - path: the file.
//
// Returns:
//   - error: the write failure.
func (t *Term) Snapshot(path string) error {
	err := os.WriteFile(path, []byte(t.Text()+"\n"), fileMode)
	if err != nil {
		return fmt.Errorf("write snapshot: %w", err)
	}

	return nil
}

// Text returns the screen as plain text, one row per line.
//
// Returns:
//   - string: the screen.
func (t *Term) Text() string {
	return strings.Join(t.Screen(), "\n")
}

// Wait waits until the condition accepts the screen.
//
// Parameters:
//   - ctx: bounds the wait.
//   - cond: reports whether the screen is as wanted, and must not keep the slice.
//
// Returns:
//   - error: ctx's error, or [ErrExited] with the exit error when gofi exits first.
func (t *Term) Wait(ctx context.Context, cond func(screen []string) bool) error {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		if cond(t.Screen()) {
			return nil
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for the screen: %w", ctx.Err())
		case <-t.exited:
			return t.lastWait(cond)
		case <-t.changed:
		case <-ticker.C:
		}
	}
}

// WaitFor waits until the screen shows text within one row.
//
// Parameters:
//   - ctx: bounds the wait.
//   - text: the text to wait for.
//
// Returns:
//   - error: the [Term.Wait] failure.
func (t *Term) WaitFor(ctx context.Context, text string) error {
	return t.Wait(ctx, func(screen []string) bool { return Contains(screen, text) })
}

// Contains reports whether any row of a screen holds text.
//
// Parameters:
//   - screen: the rows.
//   - text: the text to find.
//
// Returns:
//   - bool: whether a row holds text.
func Contains(screen []string, text string) bool {
	for _, row := range screen {
		if strings.Contains(row, text) {
			return true
		}
	}

	return false
}

// lastWait checks the final screen of a gofi that has exited, once its last frames have arrived.
//
// Parameters:
//   - cond: reports whether the screen is as wanted.
//
// Returns:
//   - error: nil when the condition accepts the screen, or [ErrExited] with the exit error.
func (t *Term) lastWait(cond func(screen []string) bool) error {
	select {
	case <-t.pumped:
	case <-time.After(drainTimeout):
	}

	if cond(t.Screen()) {
		return nil
	}

	if t.waitErr != nil {
		return fmt.Errorf("wait for the screen: %w: %w", ErrExited, t.waitErr)
	}

	return fmt.Errorf("wait for the screen: %w", ErrExited)
}

// containsPanic reports whether output holds a Go panic.
//
// Parameters:
//   - output: the terminal output.
//
// Returns:
//   - bool: whether a panic was printed.
func containsPanic(output string) bool {
	return strings.Contains(output, "panic:") || strings.Contains(output, "experienced a panic")
}

// screenLines reads the rows of the emulator's screen as plain text.
//
// Parameters:
//   - emu: the emulator. The caller has locked it.
//
// Returns:
//   - []string: one string per row, without trailing spaces.
func screenLines(emu *cvt.Emulator) []string {
	lines := make([]string, 0, emu.Height())

	var text strings.Builder

	for row := range emu.Height() {
		text.Reset()

		for col := range emu.Width() {
			cell := emu.CellAt(col, row)

			switch {
			case cell == nil, cell.Content == "" && cell.Width > 0:
				_ = text.WriteByte(' ')
			case cell.Width == 0:
				// The right half of a wide character.
			default:
				_, _ = text.WriteString(cell.Content)
			}
		}

		lines = append(lines, strings.TrimRight(text.String(), " "))
	}

	return lines
}
