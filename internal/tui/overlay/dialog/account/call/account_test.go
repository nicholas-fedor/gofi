// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package call

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	signinmocks "github.com/nicholas-fedor/gofi/internal/signin/mocks"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/call/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
)

// errRefused is the failure the fake accounts give.
var errRefused = errors.New("refused")

// owner stands for the dialog that makes the calls.
type owner struct {
	// name tells two owners apart.
	name string
}

// over returns an account of the subsonic kind over the accounts passed in, whose calls run at once
// under the test's context. The account has the key passed in, and is that of a dialog that edits
// the source when the caller says so.
//
// Parameters:
//   - t: the test.
//   - accts: the accounts.
//   - key: the source's key, or "" for an add.
//   - edits: whether the dialog edits the source.
//
// Returns:
//   - *Account: the account.
//   - *owner: the dialog the calls name.
func over(t *testing.T, accts Accounts, key string, edits bool) (*Account, *owner) {
	t.Helper()

	dlg := &owner{name: "dialog"}

	return &Account{
		Accounts: accts, Target: nil, Owner: dlg, Key: key, Kind: accounts.KindSubsonic, Edits: edits,
		Run: func(fn func(ctx context.Context) tea.Msg) tea.Cmd {
			return func() tea.Msg { return fn(t.Context()) }
		},
	}, dlg
}

// inputs returns what a dialog gives a sign-in.
//
// Returns:
//   - *signin.Inputs: the fields.
func inputs() *signin.Inputs {
	return &signin.Inputs{Text: map[string]string{signin.FieldURL: "https://music.example"}}
}

// TestTest covers a test of a login. An edit tests the edited source, and an add tests a new
// source of the kind.
func TestTest(t *testing.T) {
	t.Parallel()

	in := inputs()
	found := signin.Result{Summary: "Navidrome 0.58", Albums: 12}

	t.Run("add", func(t *testing.T) {
		t.Parallel()

		accts := mocks.NewMockAccounts(t)
		accts.EXPECT().Test(mock.Anything, accounts.KindSubsonic, "password", in).Return(found, nil)

		acct, dlg := over(t, accts, "", false)
		msg := acct.Test(3, "password", in)()

		assert.Equal(t, TestedMsg{Err: nil, Owner: dlg, Found: found, Gen: 3}, msg)
	})

	t.Run("edit", func(t *testing.T) {
		t.Parallel()

		accts := mocks.NewMockAccounts(t)
		accts.EXPECT().TestEdit(mock.Anything, "subsonic:1", "password", in).Return(signin.Result{}, errRefused)

		acct, dlg := over(t, accts, "subsonic:1", true)
		msg := acct.Test(4, "password", in)()

		assert.Equal(t, TestedMsg{Err: errRefused, Owner: dlg, Found: signin.Result{}, Gen: 4}, msg)
	})
}

// TestAdd covers an add. It checks the kind, then begins and adds under the name the check gave.
// A check that refuses adds nothing. Over a target it makes the target's call.
func TestAdd(t *testing.T) {
	t.Parallel()

	in := inputs()

	t.Run("source", func(t *testing.T) {
		t.Parallel()

		accts := mocks.NewMockAccounts(t)
		flow := signinmocks.NewMockFlow(t)
		conn := source.Connection{Key: "subsonic:2"}

		accts.EXPECT().CheckNew(mock.Anything, accounts.KindSubsonic, "").Return("Navidrome 2", nil)
		accts.EXPECT().Begin(mock.Anything, accounts.KindSubsonic, "password", in).Return(flow, nil)
		accts.EXPECT().Add(mock.Anything, accounts.KindSubsonic, "Navidrome 2", flow).
			Return(conn, signin.Result{Albums: 7}, nil)

		acct, dlg := over(t, accts, "", false)

		assert.Equal(t, ask.ServerAddedMsg{
			Err: nil, Conn: conn, Owner: dlg, Albums: 7, Gen: 5, Relinked: false,
		}, acct.Add(5, "password", in)())
	})

	t.Run("refused", func(t *testing.T) {
		t.Parallel()

		accts := mocks.NewMockAccounts(t)
		accts.EXPECT().CheckNew(mock.Anything, accounts.KindSubsonic, "").Return("", errRefused)

		acct, dlg := over(t, accts, "", false)

		assert.Equal(t, ask.ServerAddedMsg{
			Err: errRefused, Conn: source.Connection{}, Owner: dlg, Albums: 0, Gen: 5, Relinked: false,
		}, acct.Add(5, "password", in)())
	})

	t.Run("target", func(t *testing.T) {
		t.Parallel()

		acct, dlg := over(t, nil, "", false)

		acct.Target = &kind.Target{Submit: func(_ context.Context, made kind.Call, given *signin.Inputs) tea.Msg {
			assert.Same(t, in, given)

			return made
		}}

		assert.Equal(t, kind.Call{Owner: dlg, Method: "token", Gen: 6}, acct.Add(6, "token", in)())
	})
}

// TestSignInAgain covers a sign-in again. It begins again with the source's key and stores the
// new credentials. A start that fails stores nothing.
func TestSignInAgain(t *testing.T) {
	t.Parallel()

	in := inputs()

	accts := mocks.NewMockAccounts(t)
	flow := signinmocks.NewMockFlow(t)
	conn := source.Connection{Key: "subsonic:1"}

	accts.EXPECT().BeginAgain(mock.Anything, "subsonic:1", "password", in).Return(flow, nil).Once()
	accts.EXPECT().SignInAgain(mock.Anything, "subsonic:1", flow).Return(conn, nil).Once()

	acct, dlg := over(t, accts, "subsonic:1", false)

	assert.Equal(t, ask.ServerAddedMsg{
		Err: nil, Conn: conn, Owner: dlg, Albums: ask.NoCount, Gen: 2, Relinked: true,
	}, acct.SignInAgain(2, "password", in)())

	accts.EXPECT().BeginAgain(mock.Anything, "subsonic:1", "password", in).Return(nil, errRefused).Once()

	assert.Equal(t, ask.ServerAddedMsg{
		Err: errRefused, Conn: source.Connection{}, Owner: dlg, Albums: ask.NoCount, Gen: 3, Relinked: true,
	}, acct.SignInAgain(3, "password", in)())
}

// TestEdit covers an edit, which gives the source its new name with what the edit gives.
func TestEdit(t *testing.T) {
	t.Parallel()

	in := inputs()
	conn := source.Connection{Key: "subsonic:1"}

	accts := mocks.NewMockAccounts(t)
	accts.EXPECT().Edit(mock.Anything, "subsonic:1", "Home", "password", in).Return(conn, nil)

	acct, dlg := over(t, accts, "subsonic:1", true)

	assert.Equal(t, ask.SourceEditedMsg{Err: nil, Owner: dlg, Conn: conn, Gen: 8},
		acct.Edit(8, "Home", "password", in)())
}

// TestRename covers a rename. One that worked returns the source's name as it shows, which is the
// kind's label for an account named after its kind. One that failed returns no name.
func TestRename(t *testing.T) {
	t.Parallel()

	accts := mocks.NewMockAccounts(t)
	accts.EXPECT().Rename(mock.Anything, "youtube:1", "youtube").
		Return(accounts.Account{Kind: "youtube", Name: "youtube"}, nil).Once()
	accts.EXPECT().Rename(mock.Anything, "youtube:1", "Mine").Return(accounts.Account{}, errRefused).Once()

	acct, dlg := over(t, accts, "youtube:1", true)

	assert.Equal(t, ask.SourceRenamedMsg{Err: nil, Owner: dlg, Key: "youtube:1", Name: "YouTube", Gen: 1},
		acct.Rename(1, "youtube", "YouTube")())
	assert.Equal(t, ask.SourceRenamedMsg{Err: errRefused, Owner: dlg, Key: "youtube:1", Name: "", Gen: 2},
		acct.Rename(2, "Mine", "YouTube")())
}

// TestStart covers the start of a sign-in that waits on the user:
//   - a new source's start checks the kind and gives the name the check gave with the first step.
//   - a step that is no prompt closes the sign-in as one that needs the user.
//   - a start that fails gives no sign-in.
//   - a target begins the sign-in itself.
func TestStart(t *testing.T) {
	t.Parallel()

	in := inputs()
	prompt := signin.Prompt{Code: "ABCD"}

	t.Run("new", func(t *testing.T) {
		t.Parallel()

		accts := mocks.NewMockAccounts(t)
		flow := signinmocks.NewMockFlow(t)

		accts.EXPECT().CheckNew(mock.Anything, accounts.KindSubsonic, "").Return("Plex", nil)
		accts.EXPECT().Begin(mock.Anything, accounts.KindSubsonic, "code", in).Return(flow, nil)
		flow.EXPECT().Next(mock.Anything).Return(prompt, nil)

		acct, dlg := over(t, accts, "", false)

		assert.Equal(t, StartedMsg{Err: nil, Flow: flow, Owner: dlg, Name: "Plex", Prompt: prompt, Gen: 1},
			acct.Start(1, "code", in)())
	})

	t.Run("no prompt", func(t *testing.T) {
		t.Parallel()

		accts := mocks.NewMockAccounts(t)
		flow := signinmocks.NewMockFlow(t)

		accts.EXPECT().BeginAgain(mock.Anything, "plex:1", "code", in).Return(flow, nil)
		flow.EXPECT().Next(mock.Anything).Return(signin.Done{}, nil)
		flow.EXPECT().Close().Return(nil).Once()

		acct, dlg := over(t, accts, "plex:1", false)
		msg := acct.Start(2, "code", in)()

		assert.Equal(t, StartedMsg{
			Err: signin.ErrNeedsUser, Flow: nil, Owner: dlg, Name: "", Prompt: signin.Prompt{}, Gen: 2,
		}, msg)
	})

	t.Run("failed", func(t *testing.T) {
		t.Parallel()

		accts := mocks.NewMockAccounts(t)
		accts.EXPECT().BeginAgain(mock.Anything, "plex:1", "code", in).Return(nil, errRefused)

		acct, dlg := over(t, accts, "plex:1", false)

		assert.Equal(t, StartedMsg{
			Err: errRefused, Flow: nil, Owner: dlg, Name: "", Prompt: signin.Prompt{}, Gen: 3,
		}, acct.Start(3, "code", in)())
	})

	t.Run("target", func(t *testing.T) {
		t.Parallel()

		flow := signinmocks.NewMockFlow(t)
		flow.EXPECT().Next(mock.Anything).Return(prompt, nil)

		acct, dlg := over(t, nil, "", false)
		acct.Target = &kind.Target{Begin: func(_ context.Context, method string, _ *signin.Inputs) (signin.Flow, error) {
			assert.Equal(t, "code", method)

			return flow, nil
		}}

		assert.Equal(t, StartedMsg{Err: nil, Flow: flow, Owner: dlg, Name: "", Prompt: prompt, Gen: 4},
			acct.Start(4, "code", in)())
	})
}

// TestFinish covers the finish of an approved sign-in:
//   - an edit saves with it.
//   - a sign-in again stores it.
//   - an add adds the source under the name given.
//   - a target finishes it itself.
//   - a wait that ran out fails as an expired code.
func TestFinish(t *testing.T) {
	t.Parallel()

	conn := source.Connection{Key: "plex:1"}

	t.Run("edit", func(t *testing.T) {
		t.Parallel()

		accts := mocks.NewMockAccounts(t)
		flow := signinmocks.NewMockFlow(t)
		accts.EXPECT().EditSignIn(mock.Anything, "plex:1", "Home", flow).Return(conn, nil)

		acct, dlg := over(t, accts, "plex:1", true)

		assert.Equal(t, ask.SourceEditedMsg{Err: nil, Owner: dlg, Conn: conn, Gen: 1},
			acct.Finish(t.Context(), 1, flow, "code", "Home")())
	})

	t.Run("again", func(t *testing.T) {
		t.Parallel()

		accts := mocks.NewMockAccounts(t)
		flow := signinmocks.NewMockFlow(t)
		accts.EXPECT().SignInAgain(mock.Anything, "plex:1", flow).Return(conn, nil)

		acct, dlg := over(t, accts, "plex:1", false)

		assert.Equal(t, ask.ServerAddedMsg{
			Err: nil, Conn: conn, Owner: dlg, Albums: ask.NoCount, Gen: 2, Relinked: true,
		}, acct.Finish(t.Context(), 2, flow, "code", "")())
	})

	t.Run("add", func(t *testing.T) {
		t.Parallel()

		accts := mocks.NewMockAccounts(t)
		flow := signinmocks.NewMockFlow(t)
		accts.EXPECT().Add(mock.Anything, accounts.KindSubsonic, "Plex", flow).
			Return(conn, signin.Result{Albums: 3}, nil)

		acct, dlg := over(t, accts, "", false)

		assert.Equal(t, ask.ServerAddedMsg{
			Err: nil, Conn: conn, Owner: dlg, Albums: 3, Gen: 3, Relinked: false,
		}, acct.Finish(t.Context(), 3, flow, "code", "Plex")())
	})

	t.Run("expired", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithTimeout(t.Context(), 0)
		defer cancel()

		<-ctx.Done()

		accts := mocks.NewMockAccounts(t)
		flow := signinmocks.NewMockFlow(t)
		accts.EXPECT().SignInAgain(mock.Anything, "plex:1", flow).Return(source.Connection{}, errRefused)

		acct, _ := over(t, accts, "plex:1", false)
		msg, ok := acct.Finish(ctx, 4, flow, "code", "")().(ask.ServerAddedMsg)

		require.True(t, ok)
		require.ErrorIs(t, msg.Err, signin.ErrCodeExpired)
		assert.ErrorIs(t, msg.Err, errRefused)
	})

	t.Run("target", func(t *testing.T) {
		t.Parallel()

		flow := signinmocks.NewMockFlow(t)

		acct, dlg := over(t, nil, "", false)
		acct.Target = &kind.Target{Finish: func(_ context.Context, made kind.Call, given signin.Flow) tea.Msg {
			assert.Same(t, flow, given)

			return made
		}}

		assert.Equal(t, kind.Call{Owner: dlg, Method: "code", Gen: 5},
			acct.Finish(t.Context(), 5, flow, "code", "")())
	})
}

// TestChoose covers the finish with the option chosen. A sign-in again stores it, and an add adds
// the source under the name given without counting its albums.
func TestChoose(t *testing.T) {
	t.Parallel()

	conn := source.Connection{Key: "plex:1"}

	accts := mocks.NewMockAccounts(t)
	flow := signinmocks.NewMockFlow(t)
	accts.EXPECT().SignInAgain(mock.Anything, "plex:1", flow).Return(conn, nil)
	accts.EXPECT().Add(mock.Anything, accounts.KindSubsonic, "Plex", flow).Return(conn, signin.Result{Albums: 9}, nil)

	again, dlg := over(t, accts, "plex:1", false)
	assert.Equal(t, ask.ServerAddedMsg{
		Err: nil, Conn: conn, Owner: dlg, Albums: ask.NoCount, Gen: 1, Relinked: true,
	}, again.Choose(1, flow, "")())

	added, dlg := over(t, accts, "", false)
	assert.Equal(t, ask.ServerAddedMsg{
		Err: nil, Conn: conn, Owner: dlg, Albums: ask.NoCount, Gen: 2, Relinked: false,
	}, added.Choose(2, flow, "Plex")())
}
