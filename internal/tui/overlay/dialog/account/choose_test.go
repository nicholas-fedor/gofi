// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/choose"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/code"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// choosing returns Link Plex over linker once the user approved its code for an account with the
// servers named, listed to choose from.
//
// Parameters:
//   - t: the test.
//   - linker: the fake Plex.
//   - names: the servers' names.
//
// Returns:
//   - *Dialog: the dialog.
func choosing(t *testing.T, linker *accounts.Plex, names ...string) *Dialog {
	t.Helper()

	linker.Choices = make([]tv.Resource, 0, len(names))
	for _, name := range names {
		linker.Choices = append(linker.Choices, tv.Resource{Name: name})
	}

	d, _, cmds := linking(t, linker, nil)

	add, _ := land(t, d, cmds[0])
	require.Nil(t, add)
	require.Equal(t, len(names), d.options.Count())

	frame := drawn(t, d).Plain()
	for _, name := range names {
		require.Contains(t, frame, " "+name)
	}

	return d
}

// TestChooseOne covers an account with one server, which the approval adds at once, closing the
// dialog. From then on the add finishes the sign-in and closes it.
func TestChooseOne(t *testing.T) {
	t.Parallel()

	linker := accounts.NewPlex(t)
	d, _, cmds := linking(t, linker, nil)

	add, _ := land(t, d, cmds[0])
	require.NotNil(t, add)
	assert.Nil(t, d.pending.Flow(), "the add closes the sign-in")
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, d.status)

	_, closed := land(t, d, add)
	assert.True(t, closed)
	assert.Equal(t, []string{"start", "wait", "add " + plextest.ServerName}, linker.Calls)
}

// TestChooseSeveral covers an account with several servers. Moving the focus chooses one, which Add
// source adds, as enter on a server does. Cancel closes the dialog.
func TestChooseSeveral(t *testing.T) {
	t.Parallel()

	linker := accounts.NewPlex(t)
	d := choosing(t, linker, "Den", "Attic")

	d.Key(keymap.Down, "")
	assert.Equal(t, 1, d.options.Chosen())

	d.Key(keymap.Down, "")
	assert.Equal(t, 1, d.options.Chosen(), "Cancel chooses nothing")

	_, closed := d.Key(keymap.Enter, "")
	assert.True(t, closed)

	d.Key(keymap.Down, "")

	add, _ := d.Key(keymap.Enter, "")
	_, closed = land(t, d, add)
	assert.True(t, closed)
	assert.Contains(t, linker.Calls, "add Attic")

	again := choosing(t, accounts.NewPlex(t), "Den", "Attic")

	add, closed = again.Click(0)
	assert.NotNil(t, add, "a click on a server adds it")
	assert.False(t, closed)

	_, closed = choosing(t, accounts.NewPlex(t), "Den", "Attic").Key(keymap.Esc, "")
	assert.True(t, closed)
}

// TestChooseFailures covers the sign-in stopping. A failed wait and a refused choice say why and
// drop the options, while the dialog's own stop says nothing, and another dialog's outcome is not
// this one's.
func TestChooseFailures(t *testing.T) {
	t.Parallel()

	failing := accounts.NewPlex(t)
	failing.Err = errFake
	d, _, cmds := linking(t, failing, nil)

	land(t, d, cmds[0])
	assert.Equal(t, form.Status{Text: "Fake failure", Tone: form.ToneFailed}, d.status)
	assert.Nil(t, d.pending.Flow())

	refused := choosing(t, accounts.NewPlex(t), "Den", "Attic")
	assert.Nil(t, refused.choose(2))
	assert.False(t, refused.options.Showing())
	assert.Equal(t, form.ToneFailed, refused.status.Tone)

	held := accounts.NewPlex(t)
	held.Hold = true
	stopped, _, cmds := linking(t, held, nil)
	stopped.Release()

	_, _, ok := stopped.Land(cmds[0]())
	assert.True(t, ok)
	assert.Equal(t, form.ToneBusy, stopped.status.Tone, "the dialog's own stop says nothing")

	_, _, ok = stopped.Land(choose.ApprovedMsg{Err: nil, Owner: nil, Choose: signin.Choose{Pick: nil, Options: nil}, Gen: 0})
	assert.False(t, ok, "another dialog's outcome is not this one's")
}

// TestChooseAgain covers signing in to a Plex source again, titled Link Plex, which stores the
// account's new tokens for the source once the user approves the code.
func TestChooseAgain(t *testing.T) {
	t.Parallel()

	linker := accounts.NewPlex(t)
	d, _, cmds := linking(t, linker, boardPlex())
	assert.Equal(t, "Link Plex", d.title)

	add, _ := land(t, d, cmds[0])
	require.NotNil(t, add)

	msg, ok := add().(ask.ServerAddedMsg)
	require.True(t, ok)
	assert.True(t, msg.Relinked)
	assert.Equal(t, []string{"start", "wait", "relink " + accounts.PlexKey}, linker.Calls)
}

// TestDrawChoices covers the servers to choose from, with the chosen one marked and Cancel and Add
// source below. The server in focus is underlined and the code is gone.
func TestDrawChoices(t *testing.T) {
	t.Parallel()

	d := choosing(t, accounts.NewPlex(t), "Den", "Attic")
	designtest.Keys(t, d, keymap.Down)

	cv := drawn(t, d)
	frame := cv.Plain()

	for _, want := range []string{"╭─ Link Plex ─", "Choose a server:", "○ Den", "● Attic", "Cancel    Add source"} {
		assert.Contains(t, frame, want)
	}

	assert.NotContains(t, frame, "K 7 Q 4")
	assert.Equal(t, code.Gaps(d.options.StatusRow(d.shown().Code), choose.ChoicesRow+d.options.Count()), d.Gaps())

	var col, row int

	for i, line := range strings.Split(frame, "\n") {
		if before, _, ok := strings.Cut(line, "Attic"); ok {
			col, row = len([]rune(before)), i
		}
	}

	paint := designtest.Palette(t).Style(theme.Text, theme.Surface, true)
	paint.Underline = true
	assert.Equal(t, paint, cv.StyleAt(col, row), "the server in focus is underlined")
}
