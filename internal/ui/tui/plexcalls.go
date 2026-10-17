// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// add adds the chosen server, or links the source again, under the context of the work that
// follows an approval, which a cancel no longer stops.
//
// Parameters:
//   - server: the chosen server, or nil to link the source again.
//
// Returns:
//   - tea.Cmd: the add, which delivers a serverAddedMsg.
func (d *plexDialog) add(server *plex.Resource) tea.Cmd {
	d.phase, d.gen = plexAdding, d.gen+1
	d.status = form.Status{Text: connectingCopy, Tone: form.ToneBusy}

	linker, link, gen, relink := d.linker, d.link, d.gen, d.relink

	return d.run(func(ctx context.Context) tea.Msg {
		ctx, cancel := finishing(ctx)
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

		return serverAddedMsg{err: err, conn: conn, owner: d, albums: noCount, gen: gen, relinked: relink != ""}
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
func (d *plexDialog) approved(msg *plexApprovedMsg) tea.Cmd {
	d.stopWait()

	switch {
	case msg.err != nil:
		d.fail(msg.err)

		return nil
	case d.relink != "":
		return d.add(nil)
	case len(msg.choices) == 0:
		d.phase, d.status = plexFailed, form.Status{Text: noPlexServerCopy, Tone: form.ToneFailed}

		return nil
	case len(msg.choices) == 1:
		return d.add(&msg.choices[0])
	default:
		d.phase, d.choices, d.choice = plexChoosing, msg.choices, 0
		d.focus = form.Focus{At: 0, Count: len(msg.choices) + plexChoiceButtons}
		d.status = form.Status{Text: "", Tone: form.ToneNone}

		return nil
	}
}

// nextTick waits a second before the countdown moves on.
//
// Returns:
//   - tea.Cmd: the tick.
func (d *plexDialog) nextTick() tea.Cmd {
	gen := d.gen

	return tea.Tick(plexTick, func(time.Time) tea.Msg { return plexTickMsg{owner: d, gen: gen} })
}

// start asks plex.tv for a code.
//
// Returns:
//   - tea.Cmd: the call, which delivers a plexStartedMsg.
func (d *plexDialog) start() tea.Cmd {
	linker, gen := d.linker, d.gen

	return d.run(func(ctx context.Context) tea.Msg {
		link, err := linker.StartPlex(ctx)

		return plexStartedMsg{err: err, link: link, owner: d, gen: gen}
	})
}

// started takes in the code plex.tv gave: it shows, its countdown starts, and the wait for its
// approval runs under a context of its own that the dialog cancels when it closes.
//
// Parameters:
//   - msg: the outcome of the start.
//
// Returns:
//   - tea.Cmd: the wait and the countdown's first tick, or nil when the start failed.
func (d *plexDialog) started(msg *plexStartedMsg) tea.Cmd {
	if msg.err != nil {
		d.fail(msg.err)

		return nil
	}

	ctx, cancel := context.WithCancel(d.parent)

	d.link, d.cancel, d.phase = msg.link, cancel, plexWaiting
	if left := msg.link.ExpiresIn(); left > 0 {
		d.expires = d.now().Add(left)
	}

	linker, link, gen := d.linker, msg.link, d.gen

	return tea.Batch(func() tea.Msg {
		choices, err := linker.WaitPlex(ctx, link)

		return plexApprovedMsg{err: err, owner: d, choices: choices, gen: gen}
	}, d.nextTick())
}

// stopWait stops the wait for approval.
func (d *plexDialog) stopWait() {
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
func (d *plexDialog) tick() tea.Cmd {
	if d.phase != plexWaiting {
		return nil
	}

	if !d.expires.IsZero() && !d.now().Before(d.expires) {
		d.fail(plex.ErrLinkExpired)

		return nil
	}

	return d.nextTick()
}
