// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package prompt

import (
	"context"
	"fmt"
	"unicode/utf16"

	xwindows "github.com/charmbracelet/x/windows"
	"golang.org/x/sys/windows"
)

// keyLine is the line typed on a console so far, in the UTF-16 units the console gives.
type keyLine []uint16

// Keys and waits of a console.
const (
	// ctrlZ is the character that ends the input of a console.
	ctrlZ = '\x1a'
	// keyWait is how many milliseconds a wait for a key lasts before the context is checked again.
	keyWait = 100
)

// readChunk reads what the input has next, waiting for it until ctx ends.
//
// A read still blocked then is left to end with gofi. It changes nothing on a console, and gofi exits once
// ctx ends.
//
// Parameters:
//   - ctx: ends the wait.
//   - in: the input.
//
// Returns:
//   - []byte: the bytes read, at most 1024, which can come with an error.
//   - error: ctx's end, or the bare read failure.
func readChunk(ctx context.Context, in Input) ([]byte, error) {
	type outcome struct {
		err  error
		read []byte
	}

	done := make(chan outcome, 1)

	go func() {
		var chunk [chunkSize]byte

		n, err := in.Read(chunk[:])

		done <- outcome{read: chunk[:n], err: err}
	}()

	select {
	case <-ctx.Done():
		return nil, context.Cause(ctx) //nolint:wrapcheck // The cause says why the wait ended.
	case got := <-done:
		return got.read, got.err
	}
}

// readHidden reads a line from a console, which does not show it.
//
// It reads the keys pressed rather than the console's text. A console shows only what a program reads as
// text. The wait for a key ends with ctx, and leaves no read behind.
//
// Parameters:
//   - ctx: ends the wait for the line.
//   - in: the console.
//
// Returns:
//   - []byte: the line without its line ending.
//   - error: [ErrNoAnswer], ctx's end, or the failure to set the modes or to read.
func readHidden(ctx context.Context, in Input) ([]byte, error) {
	console := windows.Handle(in.Fd())

	var before uint32

	err := windows.GetConsoleMode(console, &before)
	if err != nil {
		return nil, fmt.Errorf("read the terminal modes: %w", err)
	}

	// In this mode the system turns ctrl+c into its signal.
	err = windows.SetConsoleMode(console, before|windows.ENABLE_PROCESSED_INPUT)
	if err != nil {
		return nil, fmt.Errorf("set the terminal modes: %w", err)
	}

	//nolint:errcheck // Nothing is left to try on a console that refuses its own modes.
	defer func() { _ = windows.SetConsoleMode(console, before) }()

	var line keyLine

	for {
		key, err := readKey(ctx, console)

		switch {
		case err != nil:
			return nil, fmt.Errorf("read answer: %w", err)
		case !line.press(&key):
		case key.Char == ctrlZ && len(line) == 0:
			return nil, ErrNoAnswer
		default:
			return erase([]byte(string(utf16.Decode(line)))), nil
		}
	}
}

// readKey reads the next key pressed or released on a console, waiting for it until ctx ends.
//
// Parameters:
//   - ctx: ends the wait. It is checked every 100 milliseconds.
//   - console: the console.
//
// Returns:
//   - [xwindows.KeyEventRecord]: the key.
//   - error: ctx's end, or the failure to wait or to read.
func readKey(ctx context.Context, console windows.Handle) (xwindows.KeyEventRecord, error) {
	var none xwindows.KeyEventRecord

	for ctx.Err() == nil {
		// The wait ends once the console has input. The count of what is unread decides, since another
		// program on the console can take the input first, and a read would then block.
		_, err := windows.WaitForSingleObject(console, keyWait)
		if err != nil {
			return none, fmt.Errorf("wait for a key: %w", err)
		}

		var unread, read uint32

		err = windows.GetNumberOfConsoleInputEvents(console, &unread)
		if err != nil {
			return none, fmt.Errorf("wait for a key: %w", err)
		}

		if unread == 0 {
			continue
		}

		var record xwindows.InputRecord

		err = xwindows.ReadConsoleInput(console, &record, 1, &read)
		if err != nil {
			return none, fmt.Errorf("read a key: %w", err)
		}

		if read == 1 && record.EventType == xwindows.KEY_EVENT {
			return record.KeyEvent(), nil
		}
	}

	return none, context.Cause(ctx) //nolint:wrapcheck // The cause says why the wait ended.
}

// press adds the character a key types to the line. A key held down types it several times.
//
// Parameters:
//   - key: the key pressed or released.
//
// Returns:
//   - bool: whether the key ends the line, as enter and ctrl+z do.
func (l *keyLine) press(key *xwindows.KeyEventRecord) bool {
	// A key types as it is pressed. Alt types as it is released, after the number of a character.
	if !key.KeyDown && key.VirtualKeyCode != windows.VK_MENU {
		return false
	}

	switch key.Char {
	case '\r', ctrlZ:
		return true
	case 0, '\n':
	default:
		for range key.RepeatCount {
			*l = append(*l, uint16(key.Char)) //nolint:gosec // A console gives a character in 16 bits.
		}
	}

	return false
}
