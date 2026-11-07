// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package harness

import (
	"context"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// TUI is a [terminal.Term] bound to a test, which it fails instead of returning errors.
type TUI struct {
	// term is the running gofi.
	term *Process
	// tb is the test that started gofi.
	tb testing.TB
}

// Answer waits for a prompt gofi asks on the terminal, such as the secrets file's passphrase
// while the TUI hands the terminal over. It types the answer and enter, and logs how the terminal
// took input as it typed, so a failure later in the test shows whether the prompt was reading.
// It fails tb with the screen when the prompt does not show.
//
// Parameters:
//   - tb: the test or subtest to fail.
//   - prompt: the prompt text.
//   - answer: the answer.
func (u *TUI) Answer(tb testing.TB, prompt, answer string) {
	tb.Helper()

	mode, err := u.term.Answer(tb.Context(), prompt, answer)
	if err != nil {
		tb.Fatalf("answer %q: %v\n%s%s", prompt, err, u.term.Text(), u.term.Sandbox().LogReport())
	}

	tb.Logf("answered %q while the terminal took input %s", prompt, mode)
}

// Cell returns the cell at a column and row, counted from 0, as [terminal.Term.Cell] does.
//
// Parameters:
//   - x: the column.
//   - y: the row.
//
// Returns:
//   - Cell: the cell.
//   - bool: false when the position is off the screen.
func (u *TUI) Cell(x, y int) (terminal.Cell, bool) {
	return u.term.Cell(x, y)
}

// Click clicks a cell as [terminal.Term.Click] does, failing the test on an error.
//
// Parameters:
//   - col: the column.
//   - row: the row.
func (u *TUI) Click(col, row int) {
	u.tb.Helper()

	err := u.term.Click(col, row)
	if err != nil {
		u.tb.Fatalf("click %d,%d: %v", col, row, err)
	}
}

// ClickText clicks the first cell of the first place text shows on the screen, failing the
// test when it shows nowhere.
//
// Parameters:
//   - text: the text to click.
func (u *TUI) ClickText(text string) {
	u.tb.Helper()

	col, row := u.Locate(text)
	u.Click(col, row)
}

// Clipboard waits until gofi puts text on the clipboard, failing tb with the screen when it does
// not within timeout.
//
// Parameters:
//   - tb: the test or subtest to fail.
//   - timeout: how long to wait.
//
// Returns:
//   - string: the text.
func (u *TUI) Clipboard(tb testing.TB, timeout time.Duration) string {
	tb.Helper()

	ctx, cancel := context.WithTimeout(tb.Context(), timeout)
	defer cancel()

	text, err := u.term.WaitClipboard(ctx)
	if err != nil {
		tb.Fatalf("read the clipboard: %v\n%s", err, u.term.Text())
	}

	return text
}

// Close quits gofi with ctrl+c and fails the test when gofi does not quit, exits with an
// error or panics. It runs again harmlessly when the test ends.
func (u *TUI) Close() {
	u.tb.Helper()

	err := u.term.Close()
	if err != nil {
		u.tb.Errorf("close gofi: %v", err)
	}
}

// DoubleClick double-clicks a cell as [terminal.Term.DoubleClick] does, failing the test on an error.
//
// Parameters:
//   - col: the column.
//   - row: the row.
func (u *TUI) DoubleClick(col, row int) {
	u.tb.Helper()

	err := u.term.DoubleClick(col, row)
	if err != nil {
		u.tb.Fatalf("double-click %d,%d: %v", col, row, err)
	}
}

// Locate returns the cell where text first shows on the screen, as [terminal.Locate] finds it. It fails
// the test with the screen when the text shows nowhere.
//
// Parameters:
//   - text: the text to find.
//
// Returns:
//   - col: the column.
//   - row: the row.
//
//nolint:nonamedreturns // Same-type returns need names.
func (u *TUI) Locate(text string) (col, row int) {
	u.tb.Helper()

	col, row, ok := terminal.Locate(u.term.Screen(), text)
	if !ok {
		u.tb.Fatalf("locate %q: not on the screen\n%s", text, u.term.Text())
	}

	return col, row
}

// Press sends key presses as [terminal.Term.Press] names them, failing the test on an error.
//
// Parameters:
//   - keys: the key names.
func (u *TUI) Press(keys ...string) {
	u.tb.Helper()

	err := u.term.Press(keys...)
	if err != nil {
		u.tb.Fatalf("press %v: %v", keys, err)
	}
}

// Resize changes the terminal size, failing the test on an error.
//
// Parameters:
//   - width: the new width in cells.
//   - height: the new height in cells.
func (u *TUI) Resize(width, height int) {
	u.tb.Helper()

	err := u.term.Resize(width, height)
	if err != nil {
		u.tb.Fatalf("resize to %dx%d: %v", width, height, err)
	}
}

// Sandbox returns gofi's isolated home.
//
// Returns:
//   - *Sandbox: the sandbox.
func (u *TUI) Sandbox() *Sandbox {
	return u.term.Sandbox()
}

// Screen returns the rows of the screen as [terminal.Term.Screen] does.
//
// Returns:
//   - []string: one string per row.
func (u *TUI) Screen() []string {
	return u.term.Screen()
}

// Snapshot writes the screen to name.txt in the test's artifact directory and logs the path. go
// test keeps that directory when run with -artifacts.
//
// Parameters:
//   - name: the file name without its extension.
//
// Returns:
//   - string: the file's path.
func (u *TUI) Snapshot(name string) string {
	u.tb.Helper()

	path := filepath.Join(u.tb.ArtifactDir(), name+".txt")

	err := u.term.Snapshot(path)
	if err != nil {
		u.tb.Fatalf("snapshot %s: %v", name, err)
	}

	u.tb.Logf("snapshot %s:\n%s", path, u.term.Text())

	return path
}

// Term returns the terminal under the test, for calls that return errors.
//
// Returns:
//   - *Process: the terminal.
func (u *TUI) Term() *Process {
	return u.term
}

// Text returns the screen as [terminal.Term.Text] does.
//
// Returns:
//   - string: the screen.
func (u *TUI) Text() string {
	return u.term.Text()
}

// Type types text one character at a time, failing the test on an error.
//
// Parameters:
//   - text: the text.
func (u *TUI) Type(text string) {
	u.tb.Helper()

	err := u.term.Type(text)
	if err != nil {
		u.tb.Fatalf("type %q: %v", text, err)
	}
}

// WaitExit waits for gofi to exit on its own, such as after q. It fails tb when gofi does not
// exit within timeout, or exits with an error or panics.
//
// Parameters:
//   - tb: the test or subtest to fail.
//   - timeout: how long to wait.
func (u *TUI) WaitExit(tb testing.TB, timeout time.Duration) {
	tb.Helper()

	ctx, cancel := context.WithTimeout(tb.Context(), timeout)
	defer cancel()

	err := u.term.WaitExit(ctx)
	if err != nil {
		tb.Fatalf("wait for gofi to exit: %v\n%s%s", err, u.term.Text(), u.term.Sandbox().LogReport())
	}
}

// WaitFor waits until a row of the screen holds text, failing tb with the screen and the end
// of the gofi log when it does not within timeout.
//
// Parameters:
//   - tb: the test or subtest to fail.
//   - text: the text to wait for.
//   - timeout: how long to wait.
func (u *TUI) WaitFor(tb testing.TB, text string, timeout time.Duration) {
	tb.Helper()

	contains := func(screen []string) bool { return terminal.Contains(screen, text) }

	u.WaitForFunc(tb, strconv.Quote(text), contains, timeout)
}

// WaitForFunc waits until cond accepts the screen, failing tb with the screen and the end of
// the gofi log when it does not within timeout.
//
// Parameters:
//   - tb: the test or subtest to fail.
//   - what: describes the wanted screen in the failure.
//   - cond: reports whether the screen is as wanted.
//   - timeout: how long to wait.
func (u *TUI) WaitForFunc(tb testing.TB, what string, cond func(screen []string) bool, timeout time.Duration) {
	tb.Helper()

	ctx, cancel := context.WithTimeout(tb.Context(), timeout)
	defer cancel()

	err := u.term.Wait(ctx, cond)
	if err != nil {
		tb.Fatalf("wait for %s: %v\n%s%s", what, err, u.term.Text(), u.term.Sandbox().LogReport())
	}
}

// WheelDown turns the wheel a step down over a cell, failing the test on an error.
//
// Parameters:
//   - col: the column.
//   - row: the row.
func (u *TUI) WheelDown(col, row int) {
	u.tb.Helper()

	err := u.term.WheelDown(col, row)
	if err != nil {
		u.tb.Fatalf("wheel down at %d,%d: %v", col, row, err)
	}
}

// Start launches gofi for a test, failing it when gofi cannot start. gofi is closed when the
// test ends, and the test fails if gofi then panics, exits with an error or leaked a credential.
// A sandbox kept with [Options.Keep] goes only after that, so the leak scan still finds its files.
//
// Parameters:
//   - tb: the test.
//   - opts: the binary, the setup and the terminal.
//
// Returns:
//   - *TUI: the running gofi.
func Start(tb testing.TB, opts Options) *TUI {
	tb.Helper()

	term, err := Launch(tb.Context(), &opts)
	if err != nil {
		tb.Fatalf("start gofi: %v", err)
	}

	tui := &TUI{term: term, tb: tb}

	tb.Cleanup(func() {
		tui.Close()

		if opts.Keep {
			err := term.Sandbox().Remove()
			if err != nil {
				tb.Errorf("%v", err)
			}
		}
	})

	return tui
}

// StartIn launches gofi for a test in a sandbox the test owns, as [LaunchIn] does. It fails the
// test when gofi cannot start. gofi is closed when the test ends, and the test fails if gofi then
// panics or exits with an error.
//
// Parameters:
//   - tb: the test.
//   - sb: the sandbox.
//   - opts: the arguments and the terminal.
//
// Returns:
//   - *TUI: the running gofi.
func StartIn(tb testing.TB, sb *Sandbox, opts Options) *TUI {
	tb.Helper()

	term, err := LaunchIn(tb.Context(), sb, &opts)
	if err != nil {
		tb.Fatalf("start gofi: %v", err)
	}

	tui := &TUI{term: term, tb: tb}

	tb.Cleanup(tui.Close)

	return tui
}
