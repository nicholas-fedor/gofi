// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/plex"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Open asks plex.tv for a code, as the dialog opens: it starts a sign-in to a new server, or to
// the source the dialog links again, and takes its first step.
//
// Returns:
//   - tea.Cmd: the call, which delivers a startedMsg.
func (d *Dialog) Open() tea.Cmd {
	accts, gen, relink := d.deps.Accounts, d.gen, d.relink

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		in := &signin.Inputs{Text: nil, Secrets: nil}

		var (
			flow signin.Flow
			err  error
		)

		if relink != "" {
			flow, err = accts.BeginAgain(ctx, relink, plex.MethodCode, in)
		} else {
			flow, err = accts.Begin(ctx, accounts.KindPlex, plex.MethodCode, in)
		}

		if err != nil {
			return startedMsg{err: err, flow: nil, prompt: signin.Prompt{}, owner: d, gen: gen}
		}

		step, err := flow.Next(ctx)
		prompt, ok := step.(signin.Prompt)

		if err != nil || !ok {
			_ = flow.Close()

			return startedMsg{err: cmp.Or(err, signin.ErrNeedsUser), flow: nil, prompt: prompt, owner: d, gen: gen}
		}

		return startedMsg{err: nil, flow: flow, prompt: prompt, owner: d, gen: gen}
	})
}

// add records the server chosen and adds it, or links the source again with it. The accounts
// manager keeps the server once it is reached, even when the dialog closes.
//
// Parameters:
//   - choice: the server's place among the choices.
//
// Returns:
//   - tea.Cmd: the add, which delivers a [signindialog.ServerAddedMsg], or nil when the choice
//     was refused.
func (d *Dialog) add(choice int) tea.Cmd {
	err := d.pick(choice)
	if err != nil {
		d.fail(err)

		return nil
	}

	d.phase, d.gen = phaseAdding, d.gen+1
	d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	accts, flow, gen, relink := d.deps.Accounts, d.flow, d.gen, d.relink

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		var (
			conn source.Connection
			err  error
		)

		if relink != "" {
			conn, err = accts.SignInAgain(ctx, relink, flow)
		} else {
			conn, _, err = accts.Add(ctx, accounts.KindPlex, flow)
		}

		return signindialog.ServerAddedMsg{
			Err: err, Conn: conn, Owner: d, Albums: signindialog.NoCount, Gen: gen, Relinked: relink != "",
		}
	})
}

// approved takes in the servers of the approved account: the only one offered, which is the
// source's own when the dialog links it again, is added, and several are listed to choose from.
//
// Parameters:
//   - msg: the outcome of the wait.
//
// Returns:
//   - tea.Cmd: the add, or nil.
func (d *Dialog) approved(msg *approvedMsg) tea.Cmd {
	d.stopWait()

	switch {
	case errors.Is(msg.err, plex.ErrNoServer):
		d.phase, d.status = phaseFailed, form.Status{Text: noServerCopy, Tone: form.ToneFailed}

		return nil
	case msg.err != nil:
		d.fail(msg.err)

		return nil
	}

	d.pick = msg.choose.Pick

	if len(msg.choose.Options) == 1 {
		return d.add(0)
	}

	d.phase, d.choices, d.choice = phaseChoosing, msg.choose.Options, 0
	d.focus = form.Focus{At: 0, Count: len(msg.choose.Options) + choiceButtons}
	d.status = form.Status{Text: "", Tone: form.ToneNone}

	return nil
}

// nextTick waits a second before the countdown moves on.
//
// Returns:
//   - tea.Cmd: the tick.
func (d *Dialog) nextTick() tea.Cmd {
	gen := d.gen

	return tea.Tick(tickEvery, func(time.Time) tea.Msg { return tickMsg{owner: d, gen: gen} })
}

// started takes in the code plex.tv gave: it shows, its countdown starts, and the wait for its
// approval runs under a context of its own that the dialog cancels when it closes.
//
// Parameters:
//   - msg: the outcome of the start.
//
// Returns:
//   - tea.Cmd: the wait and the countdown's first tick, or nil when the start failed.
func (d *Dialog) started(msg *startedMsg) tea.Cmd {
	if msg.err != nil {
		d.fail(msg.err)

		return nil
	}

	ctx, cancel := context.WithCancel(d.deps.Parent)

	d.flow, d.code, d.cancel, d.phase = msg.flow, msg.prompt.Code, cancel, phaseWaiting
	if msg.prompt.Expires > 0 {
		d.expires = d.deps.Now().Add(msg.prompt.Expires)
	}

	flow, gen := msg.flow, d.gen

	return tea.Batch(func() tea.Msg {
		step, err := flow.Next(ctx)
		choose, ok := step.(signin.Choose)

		if err == nil && !ok {
			err = signin.ErrNeedsUser
		}

		return approvedMsg{err: err, owner: d, choose: choose, gen: gen}
	}, d.nextTick())
}

// stopWait stops the wait for approval.
func (d *Dialog) stopWait() {
	if d.cancel != nil {
		d.cancel()

		d.cancel = nil
	}
}

// tick moves the countdown on while the code waits for approval, and stops the wait once the
// code expired.
//
// Returns:
//   - tea.Cmd: the next tick, or nil once the code expired or the wait ended.
func (d *Dialog) tick() tea.Cmd {
	if d.phase != phaseWaiting {
		return nil
	}

	if !d.expires.IsZero() && !d.deps.Now().Before(d.expires) {
		d.fail(plex.ErrLinkExpired)

		return nil
	}

	return d.nextTick()
}

// save starts saving the new name, unless a save is in flight or the name is empty. A name that
// did not change closes the dialog at once.
//
// Returns:
//   - tea.Cmd: the save, which delivers a [signindialog.SourceEditedMsg], or nil.
//   - bool: whether the dialog closed.
func (d *EditDialog) save() (tea.Cmd, bool) {
	name := strings.TrimSpace(d.name.Text())

	switch {
	case d.saving:
		return nil, false
	case name == "":
		d.status = form.Status{Text: status.MissingCopy + status.NameWhatCopy, Tone: form.ToneFailed}

		return nil, false
	case name == d.was:
		return nil, true
	default:
	}

	d.saving, d.gen = true, d.gen+1
	d.status = form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}

	accts, gen, key := d.deps.Accounts, d.gen, d.source

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		conn, err := accts.RenameSource(ctx, key, name)

		return signindialog.SourceEditedMsg{Err: err, Owner: d, Conn: conn, Gen: gen}
	}), false
}
