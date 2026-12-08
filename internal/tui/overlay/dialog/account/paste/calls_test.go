// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package paste

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// errNotRedirect is a pasted address the sign-in refuses.
var errNotRedirect = errors.New("not the redirect address")

// TestTrade covers trading a pasted address.
//
// The wait trades nothing before the sign-in can take a paste, and for an empty field the status
// line says to paste the address. A paste reads Connecting… and waits for its outcome, which has
// the dialog and the paste's number. A second paste starts only once that outcome is taken in.
func TestTrade(t *testing.T) {
	t.Parallel()

	var line form.Status

	owner := new(int)
	run := designtest.Run(t)
	wait := New()

	assert.Nil(t, wait.Trade(nil, &line, run, owner), "no sign-in yet")

	wait.Show(&signin.Prompt{Paste: nil})
	assert.Nil(t, wait.Trade(heldFlow{}, &line, run, owner), "a sign-in that takes no paste")

	pasted := ""
	wait.Show(&signin.Prompt{Paste: func(_ context.Context, address string) error {
		pasted = address

		return errNotRedirect
	}})

	assert.Nil(t, wait.Trade(heldFlow{}, &line, run, owner))
	assert.Equal(t, form.Status{Text: "Paste the address your browser opened", Tone: form.ToneFailed}, line)

	wait.Address().Insert("https://example.com/callback")

	cmd := wait.Trade(heldFlow{}, &line, run, owner)
	require.NotNil(t, cmd)
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, line)
	assert.Nil(t, wait.Trade(heldFlow{}, &line, run, owner), "one paste at a time")

	msg, ok := cmd().(PastedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, errNotRedirect)
	assert.Equal(t, "https://example.com/callback", pasted)

	got, gen := msg.Call()
	assert.Same(t, owner, got)
	assert.Equal(t, wait.Gen(), gen)

	wait.Traded()

	assert.NotNil(t, wait.Trade(heldFlow{}, &line, run, owner), "the paste landed")
}
