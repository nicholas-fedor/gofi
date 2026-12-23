// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package prompt

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"

	"golang.org/x/term"
)

// Input is the file answers come from, or a reader in front of one.
//
// Such a reader keeps nothing it has read from the file for a later read. A prompt waits until the file
// has input, and does not know of input the reader holds.
type Input interface {
	io.Reader
	// Fd returns the descriptor of the file behind the input, which says whether it is a terminal.
	//
	// Returns:
	//   - uintptr: the descriptor.
	Fd() uintptr
}

// Prompt asks questions and reads one line as the answer to each. It asks one question at a time.
type Prompt struct {
	// in is where the answers come from.
	in Input
	// out is where the questions go.
	out io.Writer
	// rest is what was read past the last answer, since a pipe can deliver several answers at once.
	rest []byte
}

// chunkSize is the most input read at once.
const chunkSize = 1024

// ErrNoAnswer is returned when the input ends before an answer.
var ErrNoAnswer = errors.New("no answer")

// New returns a prompt.
//
// Parameters:
//   - in: where the answers come from, such as standard input.
//   - out: where the questions go, such as standard error.
//
// Returns:
//   - *Prompt: the prompt.
func New(in Input, out io.Writer) *Prompt {
	return &Prompt{in: in, out: out, rest: nil}
}

// Ask writes a question and reads its answer, which the terminal shows as it is typed.
//
// Parameters:
//   - ctx: ends the wait for the answer.
//   - question: the question.
//
// Returns:
//   - string: the answer without its line ending.
//   - error: [ErrNoAnswer], ctx's end, or the write or read failure.
func (p *Prompt) Ask(ctx context.Context, question string) (string, error) {
	err := p.write(ctx, question)
	if err != nil {
		return "", err
	}

	answer, rest, err := readLine(ctx, p.in, p.rest)

	p.rest = rest

	if err != nil {
		if p.OnTerminal() {
			p.endLine()
		}

		return "", err
	}

	return string(answer), nil
}

// AskHidden writes a question and reads its answer, which the terminal does not show. It reads a
// piped answer as [Prompt.Ask] does.
//
// Parameters:
//   - ctx: ends the wait for the answer.
//   - question: the question.
//
// Returns:
//   - string: the answer without its line ending.
//   - error: [ErrNoAnswer], ctx's end, or the write or read failure.
func (p *Prompt) AskHidden(ctx context.Context, question string) (string, error) {
	if !p.OnTerminal() {
		return p.Ask(ctx, question)
	}

	err := p.write(ctx, question)
	if err != nil {
		return "", err
	}

	answer, err := readHidden(ctx, p.in)

	// The terminal does not show the newline typed after the answer either.
	p.endLine()

	if err != nil {
		return "", err
	}

	return string(answer), nil
}

// OnTerminal reports whether the answers are typed on a terminal rather than piped in.
//
// Returns:
//   - bool: whether the input is a terminal.
func (p *Prompt) OnTerminal() bool {
	return term.IsTerminal(int(p.in.Fd()))
}

// endLine moves the terminal to a new line after a question.
func (p *Prompt) endLine() {
	_, _ = io.WriteString(p.out, "\n") //nolint:errcheck // The newline only tidies the terminal.
}

// write writes a question, unless ctx has ended.
//
// Parameters:
//   - ctx: ends the wait for the answer.
//   - question: the question.
//
// Returns:
//   - error: ctx's end, or the write failure.
func (p *Prompt) write(ctx context.Context, question string) error {
	if ctx.Err() != nil {
		return fmt.Errorf("ask: %w", context.Cause(ctx))
	}

	_, err := io.WriteString(p.out, question)
	if err != nil {
		return fmt.Errorf("ask: %w", err)
	}

	return nil
}

// readLine reads the next line. The last line counts without a line ending.
//
// Parameters:
//   - ctx: ends the wait for the input.
//   - in: the input.
//   - read: what was read past the line before.
//
// Returns:
//   - line: the line without its line ending.
//   - rest: what was read past the line.
//   - err: [ErrNoAnswer] when the input ends before a line, ctx's end, or the read failure.
//
//nolint:nonamedreturns // Same-type returns need names.
func readLine(ctx context.Context, in Input, read []byte) (line, rest []byte, err error) {
	for {
		before, after, whole := bytes.Cut(read, []byte("\n"))
		if whole {
			return bytes.TrimRight(before, "\r"), after, nil
		}

		got, err := readChunk(ctx, in)

		read = append(read, got...)

		switch {
		case err == nil || len(got) > 0:
		case !errors.Is(err, io.EOF):
			return nil, read, fmt.Errorf("read answer: %w", err)
		case len(read) == 0:
			return nil, nil, ErrNoAnswer
		default:
			return bytes.TrimRight(read, "\r"), nil, nil
		}
	}
}

// erase returns what was typed of a line, without the control characters a terminal leaves in it:
//   - a backspace, which takes the character before it along. A terminal set to erase with the delete key
//     keeps the backspace a keyboard sends.
//   - a carriage return, which is an enter pressed before the terminal edited lines, such as while the
//     TUI had it.
//
// Parameters:
//   - line: the line, which is changed in place.
//
// Returns:
//   - []byte: the line without its backspaces, the characters they erase, and its carriage returns.
func erase(line []byte) []byte {
	kept := line[:0]

	for _, char := range line {
		switch char {
		case '\r':
		case '\b':
			_, size := utf8.DecodeLastRune(kept)

			kept = kept[:len(kept)-size]
		default:
			kept = append(kept, char)
		}
	}

	return kept
}
