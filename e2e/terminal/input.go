// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package terminal

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/creack/pty"
)

// Key timing.
const (
	// keyGap is the pause after each key press, so gofi reads keys one at a time as a person types
	// them.
	keyGap = 15 * time.Millisecond
	// escGap is the pause after esc. It is longer than the input reader's escape timeout, so the
	// next key does not merge with it into an alt+ key.
	escGap = 100 * time.Millisecond
	// ctrlC is the byte ctrl+c sends.
	ctrlC = "\x03"
)

// Answer waits up to 30 seconds for a prompt gofi asks on the terminal, and types the answer and
// enter.
//
// It says how the terminal took input as it typed. That is raw while the TUI still has it, with
// echo before the prompt reads, and without echo while a passphrase prompt reads.
//
// Parameters:
//   - ctx: bounds the wait.
//   - prompt: the prompt text.
//   - text: the answer.
//
// Returns:
//   - string: how the terminal took input as the answer was typed.
//   - error: the wait or write failure.
func (t *Term) Answer(ctx context.Context, prompt, text string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, promptTimeout)
	defer cancel()

	err := t.AwaitPrompt(ctx, prompt)
	if err != nil {
		return "", err
	}

	mode := lineMode(t.pty)

	return mode, t.write(text + "\r")
}

// AwaitPrompt waits for a prompt gofi asks on the terminal, and then until gofi has drawn nothing for
// 200 ms. An input reader that is still letting go of the terminal stops in that time. The prompt then
// reads what is typed next.
//
// Parameters:
//   - ctx: bounds the wait.
//   - prompt: the prompt text.
//
// Returns:
//   - error: the failure to wait.
func (t *Term) AwaitPrompt(ctx context.Context, prompt string) error {
	err := t.WaitFor(ctx, prompt)
	if err != nil {
		return err
	}

	return t.Settle(ctx, promptSettle)
}

// Press sends key presses in order, named as bubbletea names them:
//   - one character, such as q, /, or 2.
//   - a named key, which is enter, esc, tab, space, backspace, up, down, left, right, pgup, pgdown,
//     home, or end.
//   - shift+ an arrow or tab.
//   - ctrl+ a letter, such as ctrl+r.
//
// Parameters:
//   - keys: the key names.
//
// Returns:
//   - error: a failure for a key name it cannot send, before anything is sent, [ErrExited], or the write
//     failure.
func (t *Term) Press(keys ...string) error {
	seqs := make([]string, 0, len(keys))

	for _, key := range keys {
		seq, err := keySequence(key)
		if err != nil {
			return err
		}

		seqs = append(seqs, seq)
	}

	for _, seq := range seqs {
		err := t.write(seq)
		if err != nil {
			return err
		}

		if seq == "\x1b" {
			time.Sleep(escGap)
		} else {
			time.Sleep(keyGap)
		}
	}

	return nil
}

// Resize changes the terminal size, which sends gofi SIGWINCH.
//
// Parameters:
//   - width: the new width in cells.
//   - height: the new height in cells.
//
// Returns:
//   - error: the resize failure.
func (t *Term) Resize(width, height int) error {
	t.mu.Lock()
	t.emu.Resize(width, height)
	t.mu.Unlock()

	err := pty.Setsize(t.pty, winsize(width, height))
	if err != nil {
		return fmt.Errorf("resize terminal: %w", err)
	}

	return nil
}

// Type types text one character at a time.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - error: [ErrExited], or the write failure.
func (t *Term) Type(text string) error {
	for _, char := range text {
		err := t.write(string(char))
		if err != nil {
			return err
		}

		time.Sleep(keyGap)
	}

	return nil
}

// pumpAnswers sends the emulator's answers to terminal queries to gofi, until the emulator's input
// is closed.
func (t *Term) pumpAnswers() {
	var buf [readBuffer]byte

	for {
		n, err := t.emu.Read(buf[:])
		if n > 0 {
			// gofi may have exited, and then the answer does not matter.
			_ = t.write(string(buf[:n])) //nolint:errcheck // An answer to a gone process is dropped.
		}

		if err != nil {
			return
		}
	}
}

// pumpOutput feeds the terminal output to the emulator until the terminal closes.
func (t *Term) pumpOutput() {
	defer close(t.pumped)

	var buf [readBuffer]byte

	for {
		n, err := t.pty.Read(buf[:])
		if n > 0 {
			t.mu.Lock()

			_, _ = t.emu.Write(buf[:n]) //nolint:errcheck // The emulator only fails once closed.
			t.output = append(t.output, buf[:n]...)
			t.mu.Unlock()

			select {
			case t.changed <- struct{}{}:
			default:
			}
		}

		// Linux reports EIO once gofi and its children have closed the terminal.
		if err != nil {
			return
		}
	}
}

// reap waits for gofi to exit and records how it ended.
func (t *Term) reap() {
	t.waitErr = t.cmd.Wait()
	close(t.exited)
}

// takesInput checks that gofi still runs. A write to the terminal can succeed after gofi has exited.
//
// Returns:
//   - error: [ErrExited].
func (t *Term) takesInput() error {
	select {
	case <-t.exited:
		return fmt.Errorf("send input: %w", ErrExited)
	default:
		return nil
	}
}

// write sends bytes to gofi's terminal input.
//
// Parameters:
//   - data: the bytes.
//
// Returns:
//   - error: [ErrExited], or the write failure.
func (t *Term) write(data string) error {
	err := t.takesInput()
	if err != nil {
		return err
	}

	t.writeMu.Lock()
	defer t.writeMu.Unlock()

	_, err = t.pty.WriteString(data)
	if err != nil {
		return fmt.Errorf("write to terminal: %w", err)
	}

	return nil
}

// winsize returns a terminal size, clamped to what the terminal accepts.
//
// Parameters:
//   - width: the width in cells.
//   - height: the height in cells.
//
// Returns:
//   - *pty.Winsize: the size.
func winsize(width, height int) *pty.Winsize {
	return &pty.Winsize{
		Rows: uint16(min(max(height, 1), math.MaxUint16)),
		Cols: uint16(min(max(width, 1), math.MaxUint16)),
		X:    0,
		Y:    0,
	}
}
