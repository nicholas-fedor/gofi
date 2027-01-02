// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build unix

package terminal

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
	"github.com/nicholas-fedor/gofi/internal/ipc/tty/ttytest"
	"github.com/nicholas-fedor/gofi/internal/prompt"
)

// What the tests' screen does.
const (
	// screenTimeout bounds the waits for a hosted model to draw.
	screenTimeout = 10 * time.Second
	// whichTerminal asks a terminal what it is. A program asks as it gives the terminal back, and
	// waits half a second for the answer.
	whichTerminal = "\x1b[c"
	// thisTerminal answers that it is a VT220 with colors.
	thisTerminal = "\x1b[?62;22c"
)

// errBuild is the failure of a model that cannot start.
var errBuild = errors.New("no model")

// hostedScreen is the controlling side of a pseudo-terminal a hosted model draws on, whose output
// it keeps.
type hostedScreen struct {
	// drawn is what the program wrote.
	drawn bytes.Buffer
	// mu guards drawn.
	mu sync.Mutex
}

// ptyTerminal returns a pseudo-terminal as an attached terminal, and the screen that keeps what is
// drawn on it, both of which close when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *tty.Terminal: the attached terminal.
//   - *hostedScreen: the screen.
func ptyTerminal(t *testing.T) (*tty.Terminal, *hostedScreen) {
	t.Helper()

	side, ptmx := ttytest.Open(t)
	screen := &hostedScreen{drawn: bytes.Buffer{}, mu: sync.Mutex{}}

	var wg sync.WaitGroup

	wg.Go(func() { screen.pump(ptmx) })

	t.Cleanup(func() {
		_ = side.Close()
		_ = ptmx.Close()
		wg.Wait()
	})

	term := &tty.Terminal{
		In: side, Out: side, Resized: nil, Env: []string{"TERM=xterm-256color"}, Size: tty.Size{Width: 80, Height: 24},
	}

	return term, screen
}

// pump keeps what the program draws, and answers it as a terminal does, until the terminal closes.
//
// Parameters:
//   - ptmx: the controlling side of the pseudo-terminal.
func (s *hostedScreen) pump(ptmx *os.File) {
	buf := make([]byte, 4096)

	for {
		n, err := ptmx.Read(buf)

		s.mu.Lock()
		s.drawn.Write(buf[:n])
		s.mu.Unlock()

		if err == nil && bytes.Contains(buf[:n], []byte(whichTerminal)) {
			_, err = ptmx.WriteString(thisTerminal)
		}

		if err != nil {
			return
		}
	}
}

// waitDrawn waits until the program has drawn text, failing the test after 10 seconds.
//
// Parameters:
//   - t: the test.
//   - text: the text.
func (s *hostedScreen) waitDrawn(t *testing.T, text string) {
	t.Helper()

	require.Eventually(t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()

		return bytes.Contains(s.drawn.Bytes(), []byte(text))
	}, screenTimeout, 10*time.Millisecond, "the program draws %q", text)
}

// newFakeHost returns a host whose models are fakes. It records each model it builds, and it
// resumes while the flag passed in is true.
//
// Parameters:
//   - t: the test.
//   - resume: whether the host resumes.
//
// Returns:
//   - *Host: the host.
//   - *[]*fakeModel: the models built, in order.
func newFakeHost(t *testing.T, resume *bool) (*Host, *[]*fakeModel) {
	t.Helper()

	built := &[]*fakeModel{}
	build := func(context.Context) (Hosted, error) {
		model := &fakeModel{}
		*built = append(*built, model)

		return model, nil
	}

	return NewHost(t.Context(), build, func(context.Context) bool { return *resume }), built
}

// TestHostAttach covers a model on attached terminals.
//
// It starts on the first. A second terminal takes it over, which ends the first with
// tty.ErrReplaced, and canceling the second ends it cleanly with its farewell written. While the
// host resumes, the second terminal runs the same model, made ready for it.
func TestHostAttach(t *testing.T) {
	t.Parallel()

	resume := true
	host, built := newFakeHost(t, &resume)

	first, firstScreen := ptyTerminal(t)
	second, secondScreen := ptyTerminal(t)

	firstDone := make(chan error, 1)

	go func() { firstDone <- host.Attach(t.Context(), first) }()

	firstScreen.waitDrawn(t, "fake")

	ctx, cancel := context.WithCancel(t.Context())
	secondDone := make(chan error, 1)

	go func() { secondDone <- host.Attach(ctx, second) }()

	require.ErrorIs(t, <-firstDone, tty.ErrReplaced)
	secondScreen.waitDrawn(t, "fake")

	cancel()
	require.NoError(t, <-secondDone)
	secondScreen.waitDrawn(t, "bye")

	require.Len(t, *built, 1, "the second terminal runs the model kept")
	assert.Equal(t, 1, (*built)[0].reattached)
	assert.Nil(t, host.current, "a stopped program is forgotten")
}

// TestHostModel covers the model a terminal opens:
//   - while the host resumes, the one kept, made ready for the new terminal.
//   - while it does not, a new one, which replaces the one kept and stops it.
func TestHostModel(t *testing.T) {
	t.Parallel()

	resume := true
	host, built := newFakeHost(t, &resume)

	first, err := host.model(t.Context())
	require.NoError(t, err)

	again, err := host.model(t.Context())
	require.NoError(t, err)
	assert.Same(t, first, again, "the model opens as it was left")
	assert.Equal(t, 1, (*built)[0].reattached)

	resume = false

	fresh, err := host.model(t.Context())
	require.NoError(t, err)
	assert.NotSame(t, first.model, fresh.model, "the model opens afresh")
	assert.Len(t, *built, 2)
	assert.Equal(t, 1, (*built)[0].reattached, "a new model is not readied")
}

// TestHostModelStops covers the context of a model the host replaces, which ends with the model.
func TestHostModelStops(t *testing.T) {
	t.Parallel()

	var contexts []context.Context

	build := func(ctx context.Context) (Hosted, error) {
		contexts = append(contexts, ctx)

		return &fakeModel{}, nil
	}
	host := NewHost(t.Context(), build, func(context.Context) bool { return false })

	_, err := host.model(t.Context())
	require.NoError(t, err)

	_, err = host.model(t.Context())
	require.NoError(t, err)

	require.Len(t, contexts, 2)
	require.Error(t, contexts[0].Err(), "the model replaced stops")
	require.NoError(t, contexts[1].Err())
}

// handingModel is a model that hands its terminal over once it knows the terminal's size, and quits once
// it hears the size again.
//
// The program reports the size again as it takes the terminal back. It looks the size up in the
// background, so a test must not close the terminal before the report.
type handingModel struct {
	fakeModel

	// handOver is the command that hands the terminal over. It is nil once the model has given it.
	handOver tea.Cmd
}

// Update answers the terminal's size.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Model: the model.
//   - tea.Cmd: the command that hands the terminal over, a quit, or nil.
func (h *handingModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, sized := msg.(tea.WindowSizeMsg); !sized {
		return h, nil
	}

	if h.handOver == nil {
		return h, tea.Quit
	}

	handOver := h.handOver

	h.handOver = nil

	return h, handOver
}

// TestHostAttachEndsHandOver covers a client that quits while a function has its terminal. The host
// keeps running, and the function's context still ends, so the terminal is given back.
func TestHostAttachEndsHandOver(t *testing.T) {
	t.Parallel()

	ctx, quit := context.WithCancel(t.Context())
	defer quit()

	wait := func(ctx context.Context, _ prompt.Input, _ io.Writer) error {
		quit()
		<-ctx.Done()

		return nil
	}
	host := NewHost(t.Context(), func(modelCtx context.Context) (Hosted, error) {
		return &handingModel{fakeModel: fakeModel{}, handOver: HandOver(modelCtx, wait, nil)}, nil
	}, func(context.Context) bool { return false })
	term, _ := ptyTerminal(t)

	require.NoError(t, host.Attach(ctx, term))
	require.ErrorIs(t, ctx.Err(), context.Canceled, "the function had the terminal")
}

// TestHostAttachStalled covers a terminal that takes no more while a function writes to it, since nobody
// reads its screen. Another terminal still takes the model over.
func TestHostAttachStalled(t *testing.T) {
	t.Parallel()

	side, _ := ttytest.Open(t)
	stalled := &tty.Terminal{
		In: side, Out: side, Resized: nil, Env: []string{"TERM=xterm-256color"}, Size: tty.Size{Width: 80, Height: 24},
	}
	writing := make(chan struct{})

	write := func(_ context.Context, _ prompt.Input, out io.Writer) error {
		close(writing)

		for {
			_, err := out.Write(bytes.Repeat([]byte("?"), 4096))
			if err != nil {
				return err
			}
		}
	}

	first := true
	host := NewHost(t.Context(), func(ctx context.Context) (Hosted, error) {
		if first {
			first = false

			return &handingModel{fakeModel: fakeModel{}, handOver: HandOver(ctx, write, nil)}, nil
		}

		return &fakeModel{}, nil
	}, func(context.Context) bool { return false })

	stalledDone := make(chan error, 1)

	go func() { stalledDone <- host.Attach(t.Context(), stalled) }()

	<-writing

	term, screen := ptyTerminal(t)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)

	go func() { done <- host.Attach(ctx, term) }()

	require.ErrorIs(t, <-stalledDone, tty.ErrReplaced)
	screen.waitDrawn(t, "fake")

	cancel()
	require.NoError(t, <-done)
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

// TestHostAttachFails covers a model that cannot start. The attach returns its failure, and the
// host does not keep it.
func TestHostAttachFails(t *testing.T) {
	t.Parallel()

	var contexts []context.Context

	build := func(ctx context.Context) (Hosted, error) {
		contexts = append(contexts, ctx)

		return nil, errBuild
	}
	host := NewHost(t.Context(), build, func(context.Context) bool { return true })
	term, _ := ptyTerminal(t)

	require.ErrorIs(t, host.Attach(t.Context(), term), errBuild)
	assert.Nil(t, host.current, "a failed program is forgotten")
	assert.Nil(t, host.kept, "a failed model is not kept")
	require.Len(t, contexts, 1)
	require.Error(t, contexts[0].Err(), "a failed model's context ends")
}
