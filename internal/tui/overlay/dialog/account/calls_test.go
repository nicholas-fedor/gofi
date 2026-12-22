// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"context"
	"errors"
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/call/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/paste"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// TestDialogTest covers Test logging in with what is in the fields, which leaves the password in
// its field. The status line says the server connected, until an edit clears it.
func TestDialogTest(t *testing.T) {
	t.Parallel()

	adder := accountstest.NewSubsonic()
	d := filledDialog(t, subsonicOver(t, adder))

	d.focus.At = d.control(testControl)

	cmd, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, d.status)

	_, closed, ok := d.Land(cmd())
	require.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: "Connected · Navidrome 0.58 · 2,104 albums", Tone: form.ToneDone}, d.status)

	require.Len(t, adder.Forms, 1)
	assert.Equal(t, "https://music.home.lan", adder.Forms[0].URL)
	assert.Equal(t, "nick", adder.Forms[0].User)
	assert.Equal(t, designtest.BoardPassword, adder.Forms[0].Password.Reveal())
	assert.Equal(t, designtest.BoardPassword, d.inputs.Input(passwordField).Text(), "a test keeps the password for the add")

	d.focus.At = d.control(signin.FieldUser)
	d.Key(keymap.Backspace, "")
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.status)
}

// TestDialogAdd covers the Password field's enter adding the server.
//
// The password leaves its field for the call and the field is wiped. A second add waits for the
// first, while the status line still reads "Connecting…", and the add that succeeds closes the
// dialog.
func TestDialogAdd(t *testing.T) {
	t.Parallel()

	adder := accountstest.NewSubsonic()
	d := filledDialog(t, subsonicOver(t, adder))

	cmd, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, cmd)
	assert.True(t, d.inputs.Input(passwordField).Empty(), "the add takes the password out of its field")
	assert.True(t, d.busy)

	again, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, again, "an add in flight is not started twice")
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, d.status,
		"the wiped password reads as no empty field while the add runs")

	msg := cmd()
	assert.Equal(t, designtest.BoardPassword, adder.Forms[0].Password.Reveal())

	_, closed, ok := d.Land(msg)
	require.True(t, ok)
	assert.True(t, closed)
	assert.NotContains(t, fmt.Sprintf("%+v", msg), designtest.BoardPassword, "the outcome carries no password")
}

// TestDialogSignIn covers the dialog signing in to a server again. The sign-in goes to the
// server's key, and its outcome says so with no album count.
func TestDialogSignIn(t *testing.T) {
	t.Parallel()

	adder := accountstest.NewSubsonic()
	d := newSignIn(deps(t, subsonicOver(t, adder)), named(t, accounts.KindSubsonic), boardServer())
	d.Paste(designtest.BoardPassword)

	cmd, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, cmd)

	added, ok := cmd().(ask.ServerAddedMsg)
	require.True(t, ok)
	assert.True(t, added.Relinked)
	assert.Equal(t, ask.NoCount, added.Albums)
	assert.Equal(t, designtest.ServerKey, adder.Forms[0].User, "the sign-in names the server")
}

// TestDialogFailures covers the status lines of the failures. These are a field left empty, a
// refused login in the dialog's own words, and an outcome the dialog stopped waiting for. An add
// that fails leaves the dialog open with the password to type again.
func TestDialogFailures(t *testing.T) {
	t.Parallel()

	adder := accountstest.NewSubsonic()
	d := New(deps(t, subsonicOver(t, adder)), named(t, accounts.KindSubsonic))

	d.focus.At = d.control(actionControl)
	cmd, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: "Enter the server URL", Tone: form.ToneFailed}, d.status)

	d = filledDialog(t, subsonicOver(t, adder))
	adder.TestErr = fmt.Errorf("log in: %w", accountstest.ErrRefused)
	d.focus.At = d.control(testControl)

	cmd, _ = d.Key(keymap.Enter, "")
	stale := cmd()

	d.focus.At = d.control(testControl)
	cmd, _ = d.Key(keymap.Enter, "")

	_, _, ok := d.Land(stale)
	require.True(t, ok)
	assert.Equal(t, form.ToneBusy, d.status.Tone, "an outcome the dialog no longer waits for is dropped")

	d.Land(cmd())
	assert.Equal(t, form.Status{Text: "Wrong username or password", Tone: form.ToneFailed}, d.status)

	adder.AddErr = secrets.ErrNotOpen
	d.focus.At = d.control(actionControl)
	cmd, _ = d.Key(keymap.Enter, "")

	_, closed, _ := d.Land(cmd())
	assert.False(t, closed)
	assert.False(t, d.busy)
	assert.Equal(t, form.Status{Text: "No secrets store to keep the credentials in", Tone: form.ToneFailed}, d.status)

	_, closed, ok = d.Land(ask.ServerAddedMsg{Err: nil, Conn: source.Connection{}, Owner: d, Albums: 0, Gen: d.gen - 1})
	assert.True(t, ok)
	assert.False(t, closed, "an add the dialog no longer waits for closes nothing")
}

// TestEditSave covers Save.
//
// An empty name or address is refused without a call. A save sends the name, address, user, and
// password, wipes the password, and closes the dialog once it works. One save runs at a time. A
// refused name says so in the edit dialogs' words.
func TestEditSave(t *testing.T) {
	t.Parallel()

	editor := mocks.NewMockAccounts(t)
	d := editDialog(t, editor)

	d.name = form.NewInput(" ")
	d.focus.At = d.control(actionControl)
	cmd, closed := d.press()
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: "Enter the name", Tone: form.ToneFailed}, d.status)

	d.name, *d.inputs.Input(urlField) = form.NewInput(" Home "), form.NewInput("")
	assert.Nil(t, d.submit())
	assert.Equal(t, form.Status{Text: "Enter the server URL", Tone: form.ToneFailed}, d.status)

	*d.inputs.Input(urlField) = form.NewInput("https://music.home.lan")
	d.inputs.Input(passwordField).Insert(designtest.BoardPassword)

	editor.EXPECT().Edit(mock.Anything, designtest.ServerKey, "Home", signin.MethodPassword,
		mock.MatchedBy(func(in *signin.Inputs) bool {
			return in.Text[signin.FieldURL] == "https://music.home.lan" && in.Text[signin.FieldUser] == "nick" &&
				in.Secrets[signin.FieldPassword].Reveal() == designtest.BoardPassword
		})).Return(source.Connection{}, accounts.ErrExists).Once()

	save := d.submit()
	assert.True(t, d.inputs.Input(passwordField).Empty(), "the password leaves its field")
	assert.Equal(t, form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}, d.status)
	assert.Nil(t, d.submit(), "one save at a time")
	assert.False(t, designtest.Landed(t, d, save))
	assert.Equal(t, form.Status{Text: status.NameTakenCopy, Tone: form.ToneFailed}, d.status)

	editor.EXPECT().Edit(mock.Anything, designtest.ServerKey, "Home", signin.MethodPassword, mock.Anything).
		Return(source.Connection{}, nil).Once()

	d.focus.At = d.control(signin.FieldPassword)
	cmd, _ = d.press()
	assert.True(t, designtest.Landed(t, d, cmd), "a saved edit closes the dialog")
}

// TestEditTest covers Test logging in as the edit would. It says what the server reported or why
// the login failed, and drops an outcome it stopped waiting for.
func TestEditTest(t *testing.T) {
	t.Parallel()

	editor := mocks.NewMockAccounts(t)
	d := editDialog(t, editor)

	editor.EXPECT().TestEdit(mock.Anything, designtest.ServerKey, signin.MethodPassword, mock.Anything).
		Return(signin.Result{Summary: "Navidrome 0.58", Albums: 1}, nil).Once()

	d.focus.At = d.control(testControl)
	cmd, _ := d.press()
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, d.status)
	assert.False(t, designtest.Landed(t, d, cmd))
	assert.Equal(t, form.Status{Text: "Connected · Navidrome 0.58 · 1 album", Tone: form.ToneDone}, d.status)

	editor.EXPECT().TestEdit(mock.Anything, designtest.ServerKey, signin.MethodPassword, mock.Anything).
		Return(signin.Result{}, accountstest.ErrRefused).Once()

	stale := d.test()
	assert.False(t, designtest.Landed(t, d, d.test()))
	assert.Equal(t, form.Status{Text: "Wrong username or password", Tone: form.ToneFailed}, d.status)
	assert.NotNil(t, stale)

	d.focus.At = d.control(cancelControl)
	_, closed := d.press()
	assert.True(t, closed)
}

// TestStartFailures covers a sign-in that fails to start, for an add and for a sign-in again.
//
// The status line shows the failure. An add the accounts manager refuses first starts no sign-in.
// It also covers a test asked for while an add is in flight, which starts nothing.
func TestStartFailures(t *testing.T) {
	t.Parallel()

	accts := mocks.NewMockAccounts(t)
	accts.EXPECT().CheckNew(mock.Anything, accounts.KindSubsonic, "").Return("", errRefused).Once()

	refused := filledDialog(t, accts)
	assert.False(t, designtest.Landed(t, refused, refused.submit()))
	assert.Equal(t, form.ToneFailed, refused.status.Tone, "the refusal shows, and no sign-in starts")

	accts.EXPECT().CheckNew(mock.Anything, accounts.KindSubsonic, "").Return("", nil).Once()
	accts.EXPECT().Begin(mock.Anything, accounts.KindSubsonic, signin.MethodPassword, mock.Anything).
		Return(nil, accountstest.ErrRefused).Once()
	accts.EXPECT().BeginAgain(mock.Anything, designtest.ServerKey, signin.MethodPassword, mock.Anything).
		Return(nil, accountstest.ErrRefused).Once()

	d := filledDialog(t, accts)
	add := d.submit()
	assert.Nil(t, d.test(), "a test waits for the add")
	assert.False(t, designtest.Landed(t, d, add))
	assert.Equal(t, form.Status{Text: "Wrong username or password", Tone: form.ToneFailed}, d.status)

	again := newSignIn(deps(t, accts), named(t, accounts.KindSubsonic), boardServer())
	again.Paste(designtest.BoardPassword)

	cmd, _ := again.Key(keymap.Enter, "")
	assert.False(t, designtest.Landed(t, again, cmd))
	assert.Equal(t, form.Status{Text: "Wrong username or password", Tone: form.ToneFailed}, again.status)
}

// TestRename covers Save on the edit that renames. An unchanged name closes the dialog at once, and
// an empty or a refused one says so. One save runs at a time. A new name saved by the name's enter
// closes the dialog.
func TestRename(t *testing.T) {
	t.Parallel()

	editor := mocks.NewMockAccounts(t)
	d := newEdit(deps(t, editor), named(t, accounts.KindPlex), boardPlex())

	cmd, closed := d.Click(d.control(actionControl))
	assert.Nil(t, cmd)
	assert.True(t, closed, "an unchanged name closes the dialog")

	d.name = form.NewInput(" ")
	_, closed = d.rename()
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: "Enter the name", Tone: form.ToneFailed}, d.status)

	d.name = form.NewInput("Den")

	editor.EXPECT().Rename(mock.Anything, accountstest.PlexKey, "Den").
		Return(accounts.Account{}, accounts.ErrExists).Once()

	cmd, _ = d.rename()
	assert.Equal(t, form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}, d.status)

	_, again := d.rename()
	assert.False(t, again, "one save at a time")
	assert.False(t, designtest.Landed(t, d, cmd))
	assert.Equal(t, form.Status{Text: status.NameTakenCopy, Tone: form.ToneFailed}, d.status)

	editor.EXPECT().Rename(mock.Anything, accountstest.PlexKey, "Den").Return(accounts.Account{}, nil).Once()

	d.focus.At = d.control(nameControl)
	cmd, _ = d.press()
	assert.True(t, designtest.Landed(t, d, cmd), "a saved name closes the dialog")
}

// TestPastedCall covers a paste's outcome returning the dialog that asked and the paste's number.
func TestPastedCall(t *testing.T) {
	t.Parallel()

	d := New(Deps{Accounts: nil, Run: nil}, named(t, accounts.KindSoundCloud))

	owner, gen := paste.PastedMsg{Err: nil, Owner: d, Gen: 4}.Call()
	assert.Same(t, d, owner)
	assert.Equal(t, uint64(4), gen)
}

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
func (f *pageFlow) Next(context.Context) (signin.Step, error) {
	return signin.Prompt{
		Listening: nil, Paste: nil, Code: "", URL: "https://example.com/allow", Redirect: "", Expires: 0,
	}, nil
}

// targetKind returns a kind with one secret field, linked through a target.
//
// Returns:
//   - kind.Kind: the kind.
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
//
// Parameters:
//   - t: the test.
//   - target: the target.
//
// Returns:
//   - Deps: the dependencies.
func targetDeps(t *testing.T, target *kind.Target) Deps {
	t.Helper()

	return Deps{
		Parent: t.Context(), Accounts: nil, Logins: nil, Tools: nil,
		Target: target, Listed: nil, Run: designtest.Run(t), Now: library.BoardNow,
	}
}

// TestTargetSubmit covers a dialog over a target.
//
// Its action makes the target's call with what is in the field and wipes the secret. It shows no
// Test and reads Connecting… while the call runs. A failure reads in the kind's words, and a
// success makes the target's ask and closes the dialog.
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

	assert.Equal(t, -1, d.control(testControl), "a target tests nothing")
	assert.Equal(t, "Link", d.action)

	d.Paste("secret")

	cmd, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, cmd)
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, d.status)
	assert.True(t, d.inputs.Input("token").Empty(), "the secret leaves its field")

	_, closed, ok := d.Land(cmd())
	require.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: "Refused", Tone: form.ToneFailed}, d.status)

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

	start := d.open()
	require.NotNil(t, start)

	wait, _, ok := d.Land(start())
	require.True(t, ok)
	require.NotNil(t, wait)

	ask, closed, ok := d.Land(wait())
	require.True(t, ok)
	assert.True(t, closed)
	assert.Nil(t, ask, "a target with no ask makes none")
}
