// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Open asks plex.tv for a code, as the dialog opens.
//
// Returns:
//   - tea.Cmd: the call, which delivers a startedMsg.
func (d *Dialog) Open() tea.Cmd {
	linker, gen := d.deps.Linker, d.gen

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		link, err := linker.StartPlex(ctx)

		return startedMsg{err: err, link: link, owner: d, gen: gen}
	})
}

// add adds the chosen server, or links the source again, under the context of the work that
// follows an approval, which a cancel no longer stops.
//
// Parameters:
//   - server: the chosen server, or nil to link the source again.
//
// Returns:
//   - tea.Cmd: the add, which delivers a [signin.ServerAddedMsg].
func (d *Dialog) add(server *plex.Resource) tea.Cmd {
	d.phase, d.gen = phaseAdding, d.gen+1
	d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	linker, link, gen, relink := d.deps.Linker, d.link, d.gen, d.relink

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		ctx, cancel := accounts.Finishing(ctx)
		defer cancel()

		var (
			conn accounts.Connection
			err  error
		)

		if relink != "" {
			conn, err = linker.RelinkPlex(ctx, relink, link)
		} else {
			conn, err = linker.AddPlex(ctx, link, server)
		}

		return signin.ServerAddedMsg{
			Err: err, Conn: conn, Owner: d, Albums: signin.NoCount, Gen: gen, Relinked: relink != "",
		}
	})
}

// approved takes in the servers of the approved account: the source is linked again, the only
// server is added, and several are listed to choose from.
//
// Parameters:
//   - msg: the outcome of the wait.
//
// Returns:
//   - tea.Cmd: the add, or nil.
func (d *Dialog) approved(msg *approvedMsg) tea.Cmd {
	d.stopWait()

	switch {
	case msg.err != nil:
		d.fail(msg.err)

		return nil
	case d.relink != "":
		return d.add(nil)
	case len(msg.choices) == 0:
		d.phase, d.status = phaseFailed, form.Status{Text: noServerCopy, Tone: form.ToneFailed}

		return nil
	case len(msg.choices) == 1:
		return d.add(&msg.choices[0])
	default:
		d.phase, d.choices, d.choice = phaseChoosing, msg.choices, 0
		d.focus = form.Focus{At: 0, Count: len(msg.choices) + choiceButtons}
		d.status = form.Status{Text: "", Tone: form.ToneNone}

		return nil
	}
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

	d.link, d.cancel, d.phase = msg.link, cancel, phaseWaiting
	if left := msg.link.ExpiresIn(); left > 0 {
		d.expires = d.deps.Now().Add(left)
	}

	linker, link, gen := d.deps.Linker, msg.link, d.gen

	return tea.Batch(func() tea.Msg {
		choices, err := linker.WaitPlex(ctx, link)

		return approvedMsg{err: err, owner: d, choices: choices, gen: gen}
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
//   - tea.Cmd: the save, which delivers a [signin.SourceEditedMsg], or nil.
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

	editor, gen, key := d.deps.Editor, d.gen, d.source

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		conn, err := editor.RenameSource(ctx, key, name)

		return signin.SourceEditedMsg{Err: err, Owner: d, Conn: conn, Gen: gen}
	}), false
}
