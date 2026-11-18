// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// targetEnd is the end of a call the test target made.
type targetEnd struct {
	// err is the call's failure, or nil.
	err error
	// owner is the dialog that made the call.
	owner any
	// account is the account the call linked.
	account string
	// gen is the call's number.
	gen uint64
}

// targetDone is the ask the test target makes of a call that succeeded.
type targetDone struct{}

// pageFlow is a sign-in whose first step shows a page and whose next step is done.
type pageFlow struct {
	// closed reports whether the flow was closed.
	closed bool
}

// The test target's end names its dialog.
var _ Ended = targetEnd{}

// errTarget is the failure the test target's calls fail with.
var errTarget = errors.New("the target refused")

// Call returns the dialog that made the call, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the number.
func (e targetEnd) Call() (any, uint64) {
	return e.owner, e.gen
}

// End returns the account linked and the failure.
//
// Returns:
//   - string: the account.
//   - error: the failure, or nil.
func (e targetEnd) End() (string, error) {
	return e.account, e.err
}

// Close closes the flow.
//
// Returns:
//   - error: always nil.
func (f *pageFlow) Close() error {
	f.closed = true

	return nil
}

// Next shows the page.
//
// Returns:
//   - signin.Step: the page.
//   - error: always nil.
//

func (f *pageFlow) Next(context.Context) (signin.Step, error) {
	return signin.Prompt{
		Listening: nil, Paste: nil, Code: "", URL: "https://example.com/allow", Redirect: "", Expires: 0,
	}, nil
}

// targetKind returns a kind with one secret field, linked through a target.
func targetKind() kind.Kind {
	return kind.Kind{
		Name: "service", Label: "", Title: "Link service", Action: "Link", Busy: "", Relink: "",
		Width: 0, Rows: 0, TitlesSignIn: false, Header: nil, Decl: nil, NewForm: nil,
		Methods: []kind.Method{{
			Name: "token", Switch: "", BesideTest: false, Code: nil, Paste: nil,
			Fields: []kind.Field{{
				Name: "token", Label: "Token", What: "token", Secret: true, Visible: false, Address: false,
			}},
		}},
		Failures: []kind.Failure{{Is: errTarget, Text: "Refused", Keeps: false}},
	}
}

// targetDeps returns the dependencies of a dialog over target, with its calls run at once.
func targetDeps(t *testing.T, target *kind.Target) Deps {
	t.Helper()

	return Deps{
		Parent: t.Context(), Accounts: nil, Logins: nil, Tools: nil,
		Target: target, Listed: nil, Run: designtest.Run(t), Now: library.BoardNow,
	}
}

// TestTargetSubmit covers a dialog over a target. Its action makes the target's call with what the
// field holds and wipes the secret. It shows no Test and reads Connecting… while the call runs. A
// failure reads in the kind's words, and a success makes the target's ask and closes the dialog.
func TestTargetSubmit(t *testing.T) {
	t.Parallel()

	var (
		gave  []string
		fails = true
	)

	target := &kind.Target{
		Done: targetDone{},
		Submit: func(_ context.Context, call kind.Call, in *signin.Inputs) tea.Msg {
			secret := in.Secrets["token"]
			gave = append(gave, call.Method+" "+secret.Reveal())

			if fails {
				return targetEnd{err: errTarget, owner: call.Owner, account: "", gen: call.Gen}
			}

			return targetEnd{err: nil, owner: call.Owner, account: "", gen: call.Gen}
		},
		Begin: nil, Finish: nil,
	}

	d := New(targetDeps(t, target), targetKind())
	t.Cleanup(d.Release)

	assert.Equal(t, -1, d.Control(TestControl), "a target tests nothing")
	assert.Equal(t, "Link", d.action)

	d.Paste("secret")

	cmd, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, cmd)
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, d.Status())
	assert.True(t, d.inputs.Input("token").Empty(), "the secret leaves its field")

	_, closed, ok := d.Land(cmd())
	require.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: "Refused", Tone: form.ToneFailed}, d.Status())

	fails = false

	d.Paste("again")

	cmd, _ = d.Key(keymap.Enter, "")
	ask, closed, ok := d.Land(cmd())
	require.True(t, ok)
	assert.True(t, closed)
	require.NotNil(t, ask)
	assert.Equal(t, targetDone{}, ask())
	assert.Equal(t, []string{"token secret", "token again"}, gave)

	_, _, ok = d.Land(targetEnd{err: context.Canceled, owner: d, account: "", gen: d.gen})
	assert.True(t, ok, "a stopped call is the dialog's, and changes nothing")
}

// TestTargetFlow covers a dialog over a target whose method waits on a code. The target begins the
// sign-in, and once it is approved the target finishes it.
func TestTargetFlow(t *testing.T) {
	t.Parallel()

	flow := &pageFlow{closed: false}
	declared := targetKind()
	declared.Methods[0].Fields = nil
	declared.Methods[0].Code = &kind.Code{
		Label: "", Waiting: signindialog.WaitingCopy, Link: "", Choose: "", Intro: "", LabelRow: 0, StatusRow: 0,
		Padding: 0,
	}

	target := &kind.Target{
		Done: nil, Submit: nil,
		Begin: func(context.Context, string, *signin.Inputs) (signin.Flow, error) { return flow, nil },
		Finish: func(_ context.Context, call kind.Call, _ signin.Flow) tea.Msg {
			return targetEnd{err: nil, owner: call.Owner, account: "nick", gen: call.Gen}
		},
	}

	d := New(targetDeps(t, target), declared)
	t.Cleanup(d.Release)

	start := d.Open()
	require.NotNil(t, start)

	wait, _, ok := d.Land(start())
	require.True(t, ok)
	require.NotNil(t, wait)

	ask, closed, ok := d.Land(wait())
	require.True(t, ok)
	assert.True(t, closed)
	assert.Nil(t, ask, "a target with no ask makes none")
}
