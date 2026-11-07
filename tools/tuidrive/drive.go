// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/e2e/harness"
)

// Driver timing.
const (
	// settleQuiet is how long the output must pause before the driver prints the screen.
	settleQuiet = 150 * time.Millisecond
	// settleTimeout bounds the wait for the output to pause, which a busy screen never does.
	settleTimeout = 3 * time.Second
	// waitTimeout is the wait command's timeout when none is given.
	waitTimeout = 10 * time.Second
	// sizeFields is the field count of the resize and cell commands.
	sizeFields = 2
)

var (
	// errQuit ends the driver loop after the quit command.
	errQuit = errors.New("quit")
	// ErrUnknownCommand is returned for a driver command that does not exist.
	ErrUnknownCommand = errors.New("unknown command")
	// ErrBadArguments is returned for a driver command with the wrong arguments.
	ErrBadArguments = errors.New("bad arguments")
)

// runCommands runs driver commands, one per line, against a running gofi. After each one, once the
// output pauses, it writes the screen to out. A failed command prints its error and the
// screen, and the driver carries on. The commands are:
//
//	keys NAME...       press keys, named as [terminal.Term.Press] names them, such as keys / down enter
//	type TEXT          type the rest of the line
//	click X Y          click the left button at a cell, counted from 0
//	dclick X Y         double-click a cell
//	wheel up|down X Y  turn the wheel a step over a cell
//	resize W H         resize the terminal
//	screen             print the screen
//	wait TEXT [DUR]    wait up to DUR, such as 5s, for a row to hold TEXT (default 10s)
//	sleep DUR          pause, such as 500ms
//	cell X Y           print the text, colors and attributes of a cell
//	snapshot PATH      write the screen to a file
//	log                print the end of the gofi log
//	quit               quit gofi and report how it exited
//
// Blank lines and lines that start with # are skipped. The end of in quits too.
//
// Parameters:
//   - ctx: bounds the commands.
//   - term: the running gofi, which Drive closes.
//   - in: the commands.
//   - out: where the screens go.
//
// Returns:
//   - error: the [terminal.Term.Close] failure, or the read or write failure.
func runCommands(ctx context.Context, term *harness.Process, in io.Reader, out io.Writer) error {
	lines := bufio.NewScanner(in)

	err := printScreen(ctx, out, term, "start", nil)

	for err == nil && lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		cmdErr := runCommand(ctx, term, line, out)
		if errors.Is(cmdErr, errQuit) {
			break
		}

		err = printScreen(ctx, out, term, line, cmdErr)
	}

	err = errors.Join(err, lines.Err())

	closeErr := term.Close()
	_, writeErr := fmt.Fprintf(out, "== quit\nexit: %s\n", describeExit(closeErr))

	return errors.Join(err, closeErr, writeErr)
}

// describeExit describes how gofi ended.
//
// Parameters:
//   - err: the [terminal.Term.Close] result.
//
// Returns:
//   - string: "clean", or the error.
func describeExit(err error) string {
	if err == nil {
		return "clean"
	}

	return err.Error()
}

// printScreen writes a command's result: a heading with the terminal size, the error if any,
// and the screen once the output pauses.
//
// Parameters:
//   - ctx: bounds the wait for the output to pause.
//   - out: where the result goes.
//   - term: the running gofi.
//   - line: the command.
//   - cmdErr: the command's failure, or nil.
//
// Returns:
//   - error: the write failure.
func printScreen(ctx context.Context, out io.Writer, term *harness.Process, line string, cmdErr error) error {
	ctx, cancel := context.WithTimeout(ctx, settleTimeout)
	defer cancel()

	// A screen that keeps changing, such as one with a moving clock, is printed as it is.
	_ = term.Settle(ctx, settleQuiet) //nolint:errcheck // See above.

	width, height := term.Size()

	var text strings.Builder

	_, _ = fmt.Fprintf(&text, "== %s (%dx%d)\n", line, width, height)

	if cmdErr != nil {
		_, _ = fmt.Fprintf(&text, "error: %v\n", cmdErr)
	}

	_, _ = text.WriteString(term.Text() + "\n")

	_, err := io.WriteString(out, text.String())
	if err != nil {
		return fmt.Errorf("print screen: %w", err)
	}

	return nil
}

// runCommand runs one driver command: the commands that act on gofi here, and the rest through
// inspect.
//
// Parameters:
//   - ctx: bounds the command.
//   - term: the running gofi.
//   - line: the command line.
//   - out: where cell and log write.
//
// Returns:
//   - error: a failure that ends the driver loop for quit, [ErrUnknownCommand],
//     [ErrBadArguments], or the failure.
func runCommand(ctx context.Context, term *harness.Process, line string, out io.Writer) error {
	name, rest, _ := strings.Cut(line, " ")
	args := strings.Fields(rest)

	switch name {
	case "keys":
		return commandErr(name, term.Press(args...))
	case "type":
		return commandErr(name, term.Type(rest))
	case "click", "dclick", "wheel":
		return point(term, name, args)
	case "resize":
		return resize(term, args)
	case "sleep":
		return sleep(ctx, args)
	case "quit":
		return errQuit
	default:
		return inspect(ctx, term, name, rest, out)
	}
}

// inspect runs one driver command that reads gofi without acting on it.
//
// Parameters:
//   - ctx: bounds the command.
//   - term: the running gofi.
//   - name: the command name.
//   - rest: the command line after the name.
//   - out: where cell and log write.
//
// Returns:
//   - error: [ErrUnknownCommand], [ErrBadArguments], or the failure.
func inspect(ctx context.Context, term *harness.Process, name, rest string, out io.Writer) error {
	args := strings.Fields(rest)

	switch name {
	case "screen":
		return nil
	case "wait":
		return wait(ctx, term, args)
	case "cell":
		return cell(term, args, out)
	case "snapshot":
		return commandErr(name, term.Snapshot(strings.TrimSpace(rest)))
	case "log":
		_, err := io.WriteString(out, term.Sandbox().LogReport()+"\n")
		if err != nil {
			return fmt.Errorf("print log: %w", err)
		}

		return nil
	default:
		return fmt.Errorf("%w: %q", ErrUnknownCommand, name)
	}
}
