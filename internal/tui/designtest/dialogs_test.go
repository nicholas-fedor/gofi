// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"fmt"
	"runtime"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// keyDialog is a dialog that records its keys, accepts every message, and closes on a done message.
type keyDialog struct {
	// keys records each key and its text.
	keys []string
}

// done is the message that closes a keyDialog.
type done struct{}

// recordingTB is a test that records the failures it is told of.
//
// FailNow ends the goroutine that calls it. A test can then check how an assertion fails.
type recordingTB struct {
	testing.TB

	// failures are the failures it was told of.
	failures []string
}

// The fake is a dialog.
var _ dialog.Dialog = (*keyDialog)(nil)

// Draw draws nothing.
func (*keyDialog) Draw(*canvas.Canvas, *layout.Rect, *style.Palette) {}

// Key records the key and its text.
//
// Parameters:
//   - key: the key's name.
//   - text: the text it types.
//
// Returns:
//   - tea.Cmd: always nil.
//   - bool: always false.
func (d *keyDialog) Key(key, text string) (tea.Cmd, bool) {
	d.keys = append(d.keys, key+"="+text)

	return nil, false
}

// Land takes every message, and closes on done.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: always nil.
//   - bool: whether the message was done.
//   - bool: always true.
func (*keyDialog) Land(msg tea.Msg) (tea.Cmd, bool, bool) {
	_, closed := msg.(done)

	return nil, closed, true
}

// Click does nothing.
//
// Returns:
//   - tea.Cmd: always nil.
//   - bool: always false.
func (*keyDialog) Click(int) (tea.Cmd, bool) { return nil, false }

// Paste does nothing.
//
// Returns:
//   - tea.Cmd: always nil.
func (*keyDialog) Paste(string) tea.Cmd { return nil }

// Release does nothing.
func (*keyDialog) Release() {}

// TestDialogArea covers the rows above the player of the 120x36 boards.
func TestDialogArea(t *testing.T) {
	t.Parallel()

	assert.Equal(t, layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, DialogArea())
}

// TestRun covers the work a dialog's call runs at once, under the test's context.
func TestRun(t *testing.T) {
	t.Parallel()

	cmd := Run(t)(func(ctx context.Context) tea.Msg { return ctx.Err() })
	assert.Nil(t, cmd())
}

// TestKeys covers each key handed over with the text a key of one character types.
func TestKeys(t *testing.T) {
	t.Parallel()

	d := &keyDialog{}
	Keys(t, d, "x", "enter")

	assert.Equal(t, []string{"x=x", "enter="}, d.keys)
}

// TestLanded covers a call's outcome handed to the dialog, which closes the dialog or leaves it
// open.
func TestLanded(t *testing.T) {
	t.Parallel()

	d := &keyDialog{}

	assert.True(t, Landed(t, d, func() tea.Msg { return done{} }))
	assert.False(t, Landed(t, d, func() tea.Msg { return nil }))
}

// TestNow covers the boards' clock.
func TestNow(t *testing.T) {
	t.Parallel()

	assert.Equal(t, time.Date(2026, time.October, 9, 12, 0, 0, 0, time.UTC), Now())
}

// TestMasks covers telling an empty password field from an empty plain one.
func TestMasks(t *testing.T) {
	t.Parallel()

	plain := form.NewInput("")
	assert.False(t, Masks(t, &plain))
	assert.True(t, plain.Empty(), "the field asked about keeps no text")

	password := form.NewMaskedInput()
	assert.True(t, Masks(t, &password))
	assert.True(t, password.Empty())
}

// Errorf records a failure.
//
// Parameters:
//   - format: the failure's format.
//   - args: the values the format takes.
func (r *recordingTB) Errorf(format string, args ...any) {
	r.failures = append(r.failures, fmt.Sprintf(format, args...))
}

// FailNow ends the goroutine that calls it.
func (*recordingTB) FailNow() {
	runtime.Goexit()
}

// TestAssertSignIn covers the check of an ask for a sign-in again against the key of its source.
//
// A sign-in to the source passes, and one to another source fails once. A message that requests no
// sign-in fails at once, before the key is checked.
func TestAssertSignIn(t *testing.T) {
	t.Parallel()

	signIn := func(key string) ask.SignInSourceMsg {
		return ask.SignInSourceMsg{
			Kind: "plex", Source: ask.Source{Key: key, Name: "", URL: "", User: "", Method: ""},
		}
	}

	tests := []struct {
		msg      tea.Msg
		name     string
		failures int
	}{
		{name: "sign-in to the source", msg: signIn("plex:1"), failures: 0},
		{name: "sign-in to another source", msg: signIn("plex:2"), failures: 1},
		{name: "no sign-in", msg: ask.AgainMsg{Key: "plex:1"}, failures: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			recorder := &recordingTB{TB: t, failures: nil}
			done := make(chan struct{})

			go func() {
				defer close(done)

				//nolint:testifylint // The recorder takes the failures, and its FailNow ends this goroutine.
				AssertSignIn(recorder, "plex:1", tt.msg)
			}()

			<-done

			assert.Len(t, recorder.failures, tt.failures)
		})
	}
}
