// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// ends takes in the end of the dialog's add, sign-in, save or rename, or of its target's call.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - cmd: the ask for the secrets store, the ask the target makes of a success, or nil.
//   - closed: whether the dialog closes, because the call succeeded.
//   - ok: whether the message ends one of the dialog's calls.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *Dialog) ends(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	switch msg := msg.(type) {
	case ask.ServerAddedMsg, ask.SourceEditedMsg, ask.SourceRenamedMsg:
		return d.landed(msg)
	case Ended:
		return d.ended(msg)
	default:
		return nil, false, false
	}
}

// landed takes in the end of an add or a sign-in outside an edit, or of a save or a rename in an
// edit. A success closes the dialog. A wait the dialog stopped itself changes nothing. A closed
// secrets store hands over to the flow that opens it. Any other failure says why and stops the
// sign-in. A new source that waits for the browser, or the kind's own form, goes back to its form.
//
// Parameters:
//   - msg: the end, an [ask.ServerAddedMsg], an [ask.SourceEditedMsg] or an
//     [ask.SourceRenamedMsg].
//
// Returns:
//   - cmd: the ask for the secrets store, or nil.
//   - closed: whether the dialog closes, because the call succeeded.
//   - ok: whether the end was of the dialog's mode's call.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *Dialog) landed(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	edit, known, err := endOf(msg)
	if !known || edit != (d.mode == modeEdit) {
		return nil, false, false
	}

	d.busy = false

	switch {
	case err == nil:
		return nil, true, true
	case errors.Is(err, context.Canceled):
		return nil, false, true
	case accounts.StoreClosed(err):
		return d.handOver(err), false, true
	default:
		d.failed(d.kind.Failures.Word(err))

		return nil, false, true
	}
}

// ended takes in the end of a call the dialog's target made. A success makes the target's ask and
// closes the dialog, or names the account it linked with Done when the kind says so. A wait the
// dialog stopped itself changes nothing. Any other failure says why, in the kind's words or in
// those of the wait for the user on a page, and stops the call.
//
// Parameters:
//   - msg: the end.
//
// Returns:
//   - cmd: the ask the target makes of a success, or nil.
//   - closed: whether the dialog closes, because the call succeeded and names no account.
//   - ok: always true, since the end is the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *Dialog) ended(msg Ended) (cmd tea.Cmd, closed, ok bool) {
	account, err := msg.End()

	d.busy = false

	switch {
	case err == nil && d.kind.LinkedAs != "":
		d.showLinked(account)

		return d.told(), false, true
	case err == nil:
		return d.told(), true, true
	case errors.Is(err, context.Canceled):
		return nil, false, true
	case d.shown().Page != nil:
		d.failed(d.shown().Page.Failures.Word(err))

		return nil, false, true
	default:
		d.failed(d.kind.Failures.Word(err))

		return nil, false, true
	}
}

// showLinked names the account a link linked, with Done in focus, in place of the wait. The wait
// stops, and the sign-in is dropped.
//
// Parameters:
//   - account: the account linked.
func (d *Dialog) showLinked(account string) {
	d.closeFlow()
	d.pending.Stop()
	d.paste.Hide()

	d.linked = true
	d.status = form.Status{Text: d.kind.LinkedAs + account, Tone: form.ToneDone}
	d.focus = form.Focus{At: 0, Count: d.controls()}
}

// told returns the ask the dialog's target makes of a call that succeeded.
//
// Returns:
//   - tea.Cmd: the ask, or nil for a target that makes none.
func (d *Dialog) told() tea.Cmd {
	if d.deps.Target == nil || d.deps.Target.Done == nil {
		return nil
	}

	done := d.deps.Target.Done

	return func() tea.Msg { return done }
}

// endOf returns whether a message ends an add, a sign-in, a save or a rename, whether that call
// was an edit's, and the failure it carries.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - edit: whether the call was an edit's, a save or a rename.
//   - known: whether the message ends such a call.
//   - err: the call's failure, or nil.
//
//nolint:nonamedreturns // Same-type returns need names.
func endOf(msg tea.Msg) (edit, known bool, err error) {
	switch msg := msg.(type) {
	case ask.ServerAddedMsg:
		return false, true, msg.Err
	case ask.SourceEditedMsg:
		return true, true, msg.Err
	case ask.SourceRenamedMsg:
		return true, true, msg.Err
	default:
		return false, false, nil
	}
}
