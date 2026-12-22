// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	gofiaccounts "github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/code"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// boardPlexElapsed is how long the Link Plex board's clock has run since plex.tv gave its code,
// which leaves 14:32 on the code.
const boardPlexElapsed = plextest.LinkExpiresIn*time.Second - accounts.BoardPlexLeft

// errFake is a failure the tests give the dialog.
var errFake = errors.New("fake failure")

// boardPlex returns the Plex server the Sources board lists, to sign in to again or edit.
//
// Returns:
//   - *ask.Source: the server.
func boardPlex() *ask.Source {
	return &ask.Source{Key: accounts.PlexKey, Name: "Plex", URL: "", User: "", Method: ""}
}

// linking returns Link Plex over the fake Plex as it opened with its code showing.
//
// The dialog is for a new server, or for the source passed in to sign in to again. It also returns
// the time its countdown counts with, which the test moves, and the commands that wait for approval
// and tick.
//
// Parameters:
//   - t: the test.
//   - linker: the fake Plex.
//   - src: the source to sign in to again, or nil for a new server.
//
// Returns:
//   - *Dialog: the dialog.
//   - *time.Time: the time the countdown counts with.
//   - []tea.Cmd: the commands.
func linking(t *testing.T, linker *accounts.Plex, src *ask.Source) (*Dialog, *time.Time, []tea.Cmd) {
	t.Helper()

	at := library.BoardNow()
	given := deps(t, plexOver(t, linker))
	given.Now = func() time.Time { return at }

	d := New(given, named(t, gofiaccounts.KindPlex))
	if src != nil {
		d = newSignIn(given, named(t, gofiaccounts.KindPlex), src)
	}

	t.Cleanup(d.Release)

	next, _ := land(t, d, d.open())

	batch, ok := next().(tea.BatchMsg)
	require.True(t, ok, "the wait and the countdown's tick")

	return d, &at, batch
}

// plexBoard returns the Link Plex dialog its board shows. The code waits for approval with 14:32
// left by [library.BoardNow], and the focus is on Copy link.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Dialog: the dialog.
func plexBoard(t *testing.T) *Dialog {
	t.Helper()

	held := accounts.NewPlex(t)
	held.Hold = true

	d, at, _ := linking(t, held, nil)
	*at = at.Add(boardPlexElapsed)
	require.Contains(t, drawn(t, d).Plain(), "expires in 14:32")

	return d
}

// drawn draws the dialog over the rows above the player at 120x36 and returns the frame.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//
// Returns:
//   - *canvas.Canvas: the frame.
func drawn(t *testing.T, d *Dialog) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)

	d.Draw(cv, &area, pal)

	return cv
}

// TestOpen covers what the dialog starts as it opens. A method with no fields requests its code at
// once. A method with fields waits for the user, and so does an edit.
func TestOpen(t *testing.T) {
	t.Parallel()

	linker := accounts.NewPlex(t)
	d, _, _ := linking(t, linker, nil)

	assert.Equal(t, plextest.LinkCode, d.pending.Code())
	assert.Equal(t, []string{"start"}, linker.Calls)

	assert.Nil(t, New(deps(t, accounts.NewAccounts(t)), named(t, gofiaccounts.KindJellyfin)).open(), "Quick Connect needs the address")
	assert.Nil(t, New(deps(t, accounts.NewAccounts(t)), named(t, gofiaccounts.KindSubsonic)).open())
	assert.Nil(t, newEdit(deps(t, accounts.NewAccounts(t)), named(t, gofiaccounts.KindPlex), boardPlex()).open())
}

// TestCountdown covers the status line counting down how long the code is valid for, and the code
// expiring. The dialog drops the code and says so. It also covers a tick after the wait ended,
// which changes nothing.
func TestCountdown(t *testing.T) {
	t.Parallel()

	held := accounts.NewPlex(t)
	held.Hold = true
	d, at, _ := linking(t, held, nil)

	assert.Equal(t, "Waiting for approval · expires in 15:00", d.pending.Status(d.status, d.shown().Code.Waiting).Text)

	*at = at.Add(boardPlexElapsed)

	next, _, ok := d.Land(code.TickMsg{Owner: d, Gen: d.gen})
	require.True(t, ok)
	assert.NotNil(t, next)
	assert.Equal(t, "Waiting for approval · expires in 14:32", d.pending.Status(d.status, d.shown().Code.Waiting).Text)

	*at = at.Add(accounts.BoardPlexLeft)

	next, _, _ = d.Land(code.TickMsg{Owner: d, Gen: d.gen})
	assert.Nil(t, next)
	assert.Empty(t, d.pending.Code())
	assert.Equal(t, form.Status{Text: status.CodeExpiredCopy, Tone: form.ToneFailed}, d.status)

	assert.Nil(t, d.tick(), "the wait ended")
}

// TestCopyLink covers Copy link.
//
// That button is in focus as the dialog opens. It copies the page to enter the code on, by key and
// by click. Copy code follows it and copies the code as plex.tv gave it, and Cancel closes the
// dialog.
func TestCopyLink(t *testing.T) {
	t.Parallel()

	d, _, _ := linking(t, accounts.NewPlex(t), nil)
	require.Equal(t, d.control(copyControl), d.focus.At)
	assert.Equal(t, -1, d.control(actionControl), "the code waits on its own")

	cmd, closed := d.Key(keymap.Enter, "")
	require.NotNil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, ask.CopyMsg{Text: d.shown().Code.Link}, cmd())

	cmd, closed = d.Click(d.control(copyControl))
	assert.NotNil(t, cmd)
	assert.False(t, closed)

	require.NotEmpty(t, d.pending.Code())
	assert.Equal(t, []string{copyControl, copyCodeControl, cancelControl}, d.buttons())

	cmd, closed = d.Click(d.control(copyCodeControl))
	require.NotNil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, ask.CopyMsg{Text: d.pending.Code()}, cmd())

	_, closed = d.Click(d.control(cancelControl))
	assert.True(t, closed)
}

// TestDrawAlone covers the code shown alone.
//
// Before the service gave a code, the line shows the page and the dialog is connecting. It also
// covers a failure, which drops the code and says why.
func TestDrawAlone(t *testing.T) {
	t.Parallel()

	starting := New(deps(t, accounts.NewAccounts(t)), named(t, gofiaccounts.KindPlex))
	starting.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	frame := drawn(t, starting).Plain()
	assert.Contains(t, frame, "╭─ Link Plex ─")
	assert.Contains(t, frame, "Open plex.tv/link and enter:")
	assert.Contains(t, frame, "◐ "+status.ConnectingCopy)
	plex := named(t, gofiaccounts.KindPlex).Methods[0].Code
	assert.Equal(t, code.Gaps(plex.StatusRow, plex.LabelRow+1+signindialog.CodeRows), starting.Gaps())

	held := accounts.NewPlex(t)
	held.Hold = true
	d, _, _ := linking(t, held, nil)
	assert.Contains(t, drawn(t, d).Plain(), "K 7 Q 4")

	d.fail(errFake)

	frame = drawn(t, d).Plain()
	assert.NotContains(t, frame, "K 7 Q 4")
	assert.Contains(t, frame, "× Fake failure")

	none := accounts.NewPlex(t)
	none.Choices = nil
	empty, _, cmds := linking(t, none, nil)
	land(t, empty, cmds[0])
	assert.Equal(t, status.Failed(tv.ErrNoServer), empty.status)
}
