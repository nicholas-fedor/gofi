// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package main

import (
	"context"
	"fmt"
	"image/color"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/e2e/harness"
)

// channelShift turns a 16-bit color channel into 8 bits.
const channelShift = 8

// cell prints the text, colors, and attributes of the cell at X Y.
//
// Parameters:
//   - term: the running gofi.
//   - args: the column and the row.
//   - out: where the cell goes.
//
// Returns:
//   - error: [ErrBadArguments], or the write failure.
func cell(term *harness.Process, args []string, out io.Writer) error {
	col, row, err := pair(args)
	if err != nil {
		return err
	}

	found, ok := term.Cell(col, row)
	if !ok {
		return fmt.Errorf("%w: %d %d is off the screen", ErrBadArguments, col, row)
	}

	_, err = fmt.Fprintf(out, "cell %d %d: %q fg=%s bg=%s bold=%t faint=%t italic=%t reverse=%t underline=%t\n",
		col, row, found.Text, hexColor(found.Fg), hexColor(found.Bg), found.Bold, found.Faint, found.Italic,
		found.Reverse, found.Underline)
	if err != nil {
		return fmt.Errorf("print cell: %w", err)
	}

	return nil
}

// commandErr names the command that a failure of the terminal comes from.
//
// Parameters:
//   - name: the command name.
//   - err: the terminal's result.
//
// Returns:
//   - error: err with the command's name, or nil when err is nil.
func commandErr(name string, err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("%s: %w", name, err)
}

// hexColor writes a color as #rrggbb.
//
// Parameters:
//   - c: the color, or nil.
//
// Returns:
//   - string: the hex color, or "default" for nil.
func hexColor(c color.Color) string {
	if c == nil {
		return "default"
	}

	red, green, blue, _ := c.RGBA()

	return fmt.Sprintf("#%02x%02x%02x", red>>channelShift, green>>channelShift, blue>>channelShift)
}

// pair parses the two numbers of the resize and cell commands.
//
// Parameters:
//   - args: the arguments.
//
// Returns:
//   - first: the first number.
//   - second: the second number.
//   - err: [ErrBadArguments].
//
//nolint:nonamedreturns // Same-type returns need names.
func pair(args []string) (first, second int, err error) {
	if len(args) != sizeFields {
		return 0, 0, fmt.Errorf("%w: want two numbers, got %q", ErrBadArguments, args)
	}

	first, firstErr := strconv.Atoi(args[0])
	second, secondErr := strconv.Atoi(args[1])

	if firstErr != nil || secondErr != nil {
		return 0, 0, fmt.Errorf("%w: want two numbers, got %q", ErrBadArguments, args)
	}

	return first, second, nil
}

// point runs a "click X Y", "dclick X Y", "wheel up X Y", or "wheel down X Y" mouse command.
//
// Parameters:
//   - term: the running gofi.
//   - name: the command name.
//   - args: the cell, after the way the wheel turns for wheel.
//
// Returns:
//   - error: [ErrBadArguments], or [terminal.ErrExited].
func point(term *harness.Process, name string, args []string) error {
	if name != "wheel" {
		col, row, err := pair(args)
		if err != nil {
			return err
		}

		if name == "dclick" {
			return commandErr(name, term.DoubleClick(col, row))
		}

		return commandErr(name, term.Click(col, row))
	}

	if len(args) == 0 {
		return fmt.Errorf("%w: want up or down and a cell", ErrBadArguments)
	}

	col, row, err := pair(args[1:])
	if err != nil {
		return err
	}

	switch args[0] {
	case "up":
		return commandErr(name, term.WheelUp(col, row))
	case "down":
		return commandErr(name, term.WheelDown(col, row))
	default:
		return fmt.Errorf("%w: want up or down, got %q", ErrBadArguments, args[0])
	}
}

// resize resizes the terminal to W H.
//
// Parameters:
//   - term: the running gofi.
//   - args: the width and the height.
//
// Returns:
//   - error: [ErrBadArguments], or the resize failure.
func resize(term *harness.Process, args []string) error {
	width, height, err := pair(args)
	if err != nil {
		return err
	}

	return commandErr("resize", term.Resize(width, height))
}

// sleep pauses for a duration.
//
// Parameters:
//   - ctx: cuts the pause short.
//   - args: the duration, such as "500ms".
//
// Returns:
//   - error: [ErrBadArguments], or ctx's error.
func sleep(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("%w: want one duration, got %q", ErrBadArguments, args)
	}

	pause, err := time.ParseDuration(args[0])
	if err != nil {
		return fmt.Errorf("%w: %w", ErrBadArguments, err)
	}

	select {
	case <-ctx.Done():
		return fmt.Errorf("sleep: %w", ctx.Err())
	case <-time.After(pause):
		return nil
	}
}

// wait waits for TEXT, whose last word is the timeout when it reads as a duration.
//
// Parameters:
//   - ctx: bounds the wait.
//   - term: the running gofi.
//   - args: the words of the text and then the timeout if any.
//
// Returns:
//   - error: [ErrBadArguments], or the [terminal.Term.WaitFor] failure.
func wait(ctx context.Context, term *harness.Process, args []string) error {
	timeout := waitTimeout

	if len(args) > 1 {
		last, err := time.ParseDuration(args[len(args)-1])
		if err == nil {
			timeout, args = last, args[:len(args)-1]
		}
	}

	if len(args) == 0 {
		return fmt.Errorf("%w: want the text to wait for", ErrBadArguments)
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	return commandErr("wait", term.WaitFor(ctx, strings.Join(args, " ")))
}
