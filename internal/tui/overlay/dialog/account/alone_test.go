// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/code"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// errFake is a failure the tests hand the dialog.
var errFake = errors.New("fake failure")

// boardPlex returns the Plex server the Sources board lists, to sign in to again or edit.
func boardPlex() *ask.Source {
	return &ask.Source{Key: accounts.PlexKey, Name: "Plex", URL: "", User: "", Method: ""}
}

// linking returns Link Plex over linker as it opened with its code showing. The dialog is for a
// new server, or for src to sign in to again. It also returns the time its countdown counts with,
// which the test moves, and the commands that wait for approval and tick.
func linking(t *testing.T, linker *accounts.Plex, src *ask.Source) (*Dialog, *time.Time, []tea.Cmd) {
	t.Helper()

	at := library.BoardNow()
	given := deps(t, plexOver(t, linker))
	given.Now = func() time.Time { return at }

	d := New(given, kind.Plex())
	if src != nil {
		d = NewSignIn(given, kind.Plex(), src)
	}

	t.Cleanup(d.Release)

	next, _ := land(t, d, d.Open())

	batch, ok := next().(tea.BatchMsg)
	require.True(t, ok, "the wait and the countdown's tick")

	return d, &at, batch
}

// drawn draws the dialog over the rows above the player at 120x36 and returns the frame.
func drawn(t *testing.T, d *Dialog) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)

	d.Draw(cv, &area, pal)

	return cv
}

// TestOpen covers what the dialog starts as it opens: a method with no fields asks for its code
// at once, and a method with fields and an edit wait for the user.
func TestOpen(t *testing.T) {
	t.Parallel()

	linker := accounts.NewPlex(t)
	d, _, _ := linking(t, linker, nil)

	assert.Equal(t, plextest.LinkCode, d.pending.Code())
	assert.Equal(t, []string{"start"}, linker.Calls)

	assert.Nil(t, New(deps(t, accounts.NewAccounts(t)), kind.Jellyfin()).Open(), "Quick Connect needs the address")
	assert.Nil(t, New(deps(t, accounts.NewAccounts(t)), kind.Subsonic()).Open())
	assert.Nil(t, NewEdit(deps(t, accounts.NewAccounts(t)), kind.Plex(), boardPlex()).Open())
}

// TestCountdown covers the status line counting down how long the code stays valid. It covers
// the code expiring, which drops it and says so. It also covers a tick after the wait ended,
// which changes nothing.
func TestCountdown(t *testing.T) {
	t.Parallel()

	held := accounts.NewPlex(t)
	held.Hold = true
	d, at, _ := linking(t, held, nil)

	assert.Equal(t, "Waiting for approval · expires in 15:00", d.pending.Status(d.status, d.shown().Code.Waiting).Text)

	*at = at.Add(plextest.LinkExpiresIn*time.Second - accounts.BoardPlexLeft)

	next, _, ok := d.Land(code.TickMsg{Owner: d, Gen: d.gen})
	require.True(t, ok)
	assert.NotNil(t, next)
	assert.Equal(t, "Waiting for approval · expires in 14:32", d.pending.Status(d.status, d.shown().Code.Waiting).Text)

	*at = at.Add(d.pending.Left())

	next, _, _ = d.Land(code.TickMsg{Owner: d, Gen: d.gen})
	assert.Nil(t, next)
	assert.Empty(t, d.pending.Code())
	assert.Equal(t, form.Status{Text: status.CodeExpiredCopy, Tone: form.ToneFailed}, d.Status())

	assert.Nil(t, d.tick(), "the wait ended")
}

// TestCopyLink covers Copy link, which is in focus as the dialog opens. It copies the page to
// enter the code on, by key and by click. It also covers Cancel, which closes the dialog.
func TestCopyLink(t *testing.T) {
	t.Parallel()

	d, _, _ := linking(t, accounts.NewPlex(t), nil)
	require.Equal(t, d.Control(CopyControl), d.focus.At)
	assert.Equal(t, -1, d.Control(ActionControl), "the code waits on its own")

	cmd, closed := d.Key(keymap.Enter, "")
	require.NotNil(t, cmd)
	assert.False(t, closed)
	assert.Contains(t, strings.ToLower(fmt.Sprintf("%T", cmd())), "clipboard")

	cmd, closed = d.Click(d.Control(CopyControl))
	assert.NotNil(t, cmd)
	assert.False(t, closed)

	_, closed = d.Click(d.Control(CancelControl))
	assert.True(t, closed)
}

// TestDrawAlone covers the code shown alone.
//
// Before the service gave a code, the line names the page and the dialog is connecting. It also
// covers a failure, which drops the code and says why.
func TestDrawAlone(t *testing.T) {
	t.Parallel()

	starting := New(deps(t, accounts.NewAccounts(t)), kind.Plex())
	starting.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	frame := drawn(t, starting).Plain()
	assert.Contains(t, frame, "╭─ Link Plex ─")
	assert.Contains(t, frame, "Open plex.tv/link and enter:")
	assert.Contains(t, frame, "◐ "+status.ConnectingCopy)
	plex := kind.Plex().Methods[0].Code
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
	assert.Equal(t, status.Failed(tv.ErrNoServer), empty.Status())
}
