// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package paste

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// heldFlow is a sign-in that is never asked for a step.
type heldFlow struct{}

// Next hands out no step.
//
// Returns:
//   - signin.Step: always nil.
//   - error: always [signin.ErrNeedsUser].
func (heldFlow) Next(context.Context) (signin.Step, error) {
	return nil, signin.ErrNeedsUser
}

// Close closes nothing.
//
// Returns:
//   - error: always nil.
func (heldFlow) Close() error {
	return nil
}

// TestShow covers the wait as it opens, hidden with its field empty and masked, then shown with the
// sign-in's first step.
//
// Hiding it drops the paste it waited for and wipes the field.
func TestShow(t *testing.T) {
	t.Parallel()

	wait := New()
	assert.False(t, wait.Shown())
	assert.True(t, designtest.Masks(t, wait.Address()))

	wait.Show(&signin.Prompt{URL: "https://secure.soundcloud.com/authorize"})
	assert.True(t, wait.Shown())
	assert.Equal(t, "https://secure.soundcloud.com/authorize", wait.Prompt().URL)

	wait.Address().Insert("http://127.0.0.1:8765/callback?code=x")
	wait.Hide()
	assert.False(t, wait.Shown())
	assert.True(t, wait.Address().Empty())
	assert.Equal(t, uint64(1), wait.Gen(), "a paste in flight is dropped")
}

// TestResting covers the wait's own status line. It reads Connecting… while the sign-in starts and
// then Waiting for approval. When gofi cannot listen for the browser, it says why and names the
// redirect's host and port.
//
// A redirect that does not parse is named as it is.
func TestResting(t *testing.T) {
	t.Parallel()

	wait := New()
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, wait.Resting(nil))

	wait.Show(&signin.Prompt{Redirect: "http://127.0.0.1:8765/callback"})
	assert.Equal(t, form.Status{Text: signindialog.WaitingCopy, Tone: form.ToneBusy}, wait.Resting(heldFlow{}))

	wait.Show(&signin.Prompt{Redirect: "http://127.0.0.1:8765/callback", Listening: errors.New("in use")})
	assert.Equal(t, form.Status{Text: "Cannot listen on 127.0.0.1:8765 · paste the address", Tone: form.ToneWarn},
		wait.Resting(heldFlow{}))

	assert.Equal(t, "127.0.0.1:8765", redirectHost("http://127.0.0.1:8765/callback"))
	assert.Equal(t, "::bad", redirectHost("::bad"))
}
