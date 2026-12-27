// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package terminal

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/prompt"
)

// errGivenUp is why a test's terminal has to be given up.
var errGivenUp = errors.New("given up")

// TestHandOver covers what a function gets while it has the terminal, which is the terminal itself and its
// output. Its context ends once the terminal has to be given up, and says why. What the function returns is
// the outcome.
func TestHandOver(t *testing.T) {
	t.Parallel()

	reader, _ := piped(t)
	ctx, giveUp := context.WithCancelCause(t.Context())
	in, out := newInput(ctx, reader.file), &bytes.Buffer{}

	handed := &handover{ctx: t.Context(), in: os.Stdin, out: os.Stdout, run: func(
		ctx context.Context, gotIn prompt.Input, gotOut io.Writer,
	) error {
		assert.Same(t, reader.file, gotIn)
		assert.Same(t, out, gotOut)
		giveUp(errGivenUp)
		<-ctx.Done()

		return context.Cause(ctx)
	}}

	handed.SetStdin(in)
	handed.SetStdout(out)
	handed.SetStderr(nil)

	require.ErrorIs(t, handed.Run(), errGivenUp)
}

// resumedModel is a model that hands its terminal over as it starts. It quits once it has every message
// it waits for, such as the outcome and the message that the terminal is back.
type resumedModel struct {
	fakeModel

	// handOver is the command that hands the terminal over.
	handOver tea.Cmd
	// awaited is how many messages the model waits for.
	awaited int
	// sizes is how many window sizes the model still waits for beside them.
	sizes int
}

// Init hands the terminal over.
//
// Returns:
//   - tea.Cmd: the command.
func (r *resumedModel) Init() tea.Cmd {
	return r.handOver
}

// Update records the outcome, the message that the terminal is back, and what is written to the
// terminal as it is. It counts the window sizes.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Model: the model.
//   - tea.Cmd: a quit once every message came, or nil.
func (r *resumedModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg.(type) {
	case tea.ResumeMsg, tea.RawMsg, string:
		r.seen = append(r.seen, msg)
	case tea.WindowSizeMsg:
		r.sizes--
	default:
		// The program's other messages do not matter here.
	}

	if len(r.seen) == r.awaited && r.sizes <= 0 {
		return r, tea.Quit
	}

	return r, nil
}

// TestHandOverResumes covers what a program's model gets after a handover, whether the function fails
// or not. That is the outcome, and the message that the program has its terminal back.
func TestHandOverResumes(t *testing.T) {
	t.Parallel()

	for name, failure := range map[string]error{"done": nil, "failed": errGivenUp} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			model := &resumedModel{fakeModel: fakeModel{}, awaited: 2, sizes: 0, handOver: HandOver(t.Context(),
				func(context.Context, prompt.Input, io.Writer) error { return failure },
				func(err error) tea.Msg { return fmt.Sprint(err) },
			)}

			_, err := tea.NewProgram(model, tea.WithContext(t.Context()), tea.WithInput(nil),
				tea.WithOutput(io.Discard)).Run()
			require.NoError(t, err)
			assert.Equal(t, []tea.Msg{tea.ResumeMsg{}, fmt.Sprint(failure)}, model.seen)
		})
	}
}

// TestHandOverLateQuestion covers a question written to the terminal right after a handover. That
// is one whose turn came as the terminal was handed over. A program that quits right after it still reads
// the answer, which it waits for by asking the terminal what it is.
func TestHandOverLateQuestion(t *testing.T) {
	t.Parallel()

	const question = ansi.RequestModeMouseExtSgrPixel

	handed := make(chan struct{})

	// The program reads the size of the terminal as it starts and again once it has the terminal back. A quit
	// before the second size could close the terminal while the program still reads it.
	model := &resumedModel{fakeModel: fakeModel{}, awaited: 3, sizes: 2, handOver: tea.Batch(
		HandOver(t.Context(), func(context.Context, prompt.Input, io.Writer) error {
			close(handed)

			return nil
		}, func(error) tea.Msg { return "done" }),
		func() tea.Msg {
			<-handed

			return tea.Raw(question)()
		},
	)}
	term, screen := ptyTerminal(t)

	_, err := tea.NewProgram(model, tea.WithContext(t.Context()), tea.WithInput(term.In), tea.WithOutput(term.Out),
		tea.WithEnvironment(term.Env)).Run()
	require.NoError(t, err)

	screen.waitDrawn(t, question)
	screen.mu.Lock()
	defer screen.mu.Unlock()

	_, after, _ := strings.Cut(screen.drawn.String(), question)
	assert.Contains(t, after, whichTerminal)
}

// TestHandOverGivenUp covers a terminal that has to be given up before the function gets it. The
// function starts with a context that has ended.
func TestHandOverGivenUp(t *testing.T) {
	t.Parallel()

	reader, _ := piped(t)
	ctx, giveUp := context.WithCancelCause(t.Context())

	giveUp(errGivenUp)

	handed := &handover{ctx: t.Context(), in: newInput(ctx, reader.file), out: io.Discard, run: func(
		ctx context.Context, _ prompt.Input, _ io.Writer,
	) error {
		return context.Cause(ctx)
	}}

	require.ErrorIs(t, handed.Run(), errGivenUp)
}

// TestHandOverMidReport covers a program that has read the start of a mouse report with a negative number
// when it hands the terminal over. The function reads every digit typed, and so does the program afterwards.
func TestHandOverMidReport(t *testing.T) {
	t.Parallel()

	in, writer := piped(t)
	buf := make([]byte, 64)

	_, err := writer.WriteString("\x1b[<0;-1")
	require.NoError(t, err)

	_, err = in.Read(buf)
	require.NoError(t, err)

	_, err = writer.WriteString("2024-secret\n")
	require.NoError(t, err)

	handed := &handover{ctx: t.Context(), in: in, out: io.Discard, run: func(
		ctx context.Context, in prompt.Input, out io.Writer,
	) error {
		got, askErr := prompt.New(in, out).AskHidden(ctx, "Passphrase: ")
		assert.Equal(t, "2024-secret", got)

		return askErr
	}}

	require.NoError(t, handed.Run())

	_, err = writer.WriteString("12")
	require.NoError(t, err)

	read, err := in.Read(buf)
	require.NoError(t, err)
	assert.Equal(t, "12", string(buf[:read]))
}

// TestHandOverInput covers the input of a function that gets a file, and of one that gets a reader
// with no file, which reads gofi's own input.
func TestHandOverInput(t *testing.T) {
	t.Parallel()

	reader, _ := piped(t)
	own, file := os.Stdin, reader.file

	for given, want := range map[io.Reader]*os.File{file: file, strings.NewReader("ignored"): own} {
		handed := &handover{ctx: t.Context(), in: own, out: io.Discard, run: func(
			_ context.Context, got prompt.Input, _ io.Writer,
		) error {
			assert.Same(t, want, got)

			return nil
		}}

		handed.SetStdin(given)
		require.NoError(t, handed.Run())
	}
}
