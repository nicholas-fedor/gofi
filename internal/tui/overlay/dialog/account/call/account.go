// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package call

import (
	"cmp"
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
)

// Accounts signs in to the sources of an account dialog and adds them, as the accounts manager
// does.
//
// It also signs in to them again and edits them. Its calls run outside the update loop.
// Credentials go only to the secrets store, and a password is kept only until its call ends.
//
//nolint:interfacebloat // The dialog reaches each account call of the manager it stands for.
type Accounts interface {
	accounts.Declarer
	// Test signs in to a source of kind as adding it would, storing nothing.
	Test(ctx context.Context, kindName, method string, in *signin.Inputs) (signin.Result, error)
	// CheckNew refuses a kind that is not ready to add, such as YouTube without yt-dlp, and
	// returns the name a new source of kind takes, or "" for one named after its sign-in.
	CheckNew(ctx context.Context, kindName, name string) (string, error)
	// Begin starts signing in to a new source of kind, once CheckNew took the add.
	Begin(ctx context.Context, kindName, method string, in *signin.Inputs) (signin.Flow, error)
	// BeginAgain starts signing in to the source with key again.
	BeginAgain(ctx context.Context, key, method string, in *signin.Inputs) (signin.Flow, error)
	// Add finishes a sign-in Begin started and adds the source under name, or under a name no
	// source has for "". It registers the source's player.
	Add(ctx context.Context, kindName, name string, flow signin.Flow) (source.Connection, signin.Result, error)
	// SignInAgain finishes a sign-in BeginAgain started and stores the new credentials for the
	// source with key.
	SignInAgain(ctx context.Context, key string, flow signin.Flow) (source.Connection, error)
	// Edit gives the source with key its new name and records the edit, signing in again when
	// the edit gives a secret.
	Edit(ctx context.Context, key, name, method string, in *signin.Inputs) (source.Connection, error)
	// TestEdit signs in to the source with key as the edit would, storing nothing.
	TestEdit(ctx context.Context, key, method string, in *signin.Inputs) (signin.Result, error)
	// EditSignIn finishes a sign-in BeginAgain started, then gives the source with key its new
	// name and the new credentials.
	EditSignIn(ctx context.Context, key, name string, flow signin.Flow) (source.Connection, error)
	// Rename gives the source with key a new name, keeping its credentials and its player.
	Rename(ctx context.Context, key, name string) (accounts.Account, error)
	// Kept reads a credential the source with key keeps, such as its OAuth client ID.
	Kept(ctx context.Context, key, field string) (secrets.Secret, error)
}

// Account is what an account dialog's calls reach: the source with a key, a new source of a kind,
// or the target of a kind that is no source.
//
// Every call delivers an outcome with the dialog and the call's number.
type Account struct {
	// Accounts signs in to the sources, adds them and edits them.
	Accounts Accounts
	// Target is what the calls reach for a kind that is no source, or nil for a source.
	Target *kind.Target
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
	// Owner is the dialog that makes the calls, which alone takes their outcomes.
	Owner any
	// Key is the key of the source the dialog signs in to again or edits, or "" for an add.
	Key string
	// Kind is the name of the kind of source the dialog adds.
	Kind string
	// Edits reports whether the dialog edits the source with Key.
	Edits bool
}

// The accounts manager serves the account dialogs.
var _ Accounts = (*manager.Manager)(nil)

// Add signs in to a new source of the kind and adds it under the name the accounts manager gives.
//
// The manager first checks that one may be added. Over a target, Add makes the target's call.
//
// Parameters:
//   - gen: the call's number.
//   - method: the sign-in method.
//   - in: the fields.
//
// Returns:
//   - tea.Cmd: the add, which delivers an [ask.ServerAddedMsg], or the target's call, which
//     delivers the end its target gives.
func (a *Account) Add(gen uint64, method string, in *signin.Inputs) tea.Cmd {
	accts, kindName, target, owner := a.Accounts, a.Kind, a.Target, a.Owner

	if target != nil {
		call := kind.Call{Owner: owner, Method: method, Gen: gen}

		return a.Run(func(ctx context.Context) tea.Msg { return target.Submit(ctx, call, in) })
	}

	return a.Run(func(ctx context.Context) tea.Msg {
		var (
			conn  source.Connection
			found signin.Result
		)

		flow, name, err := begin(ctx, accts, "", kindName, method, in)
		if err == nil {
			conn, found, err = accts.Add(ctx, kindName, name, flow)
		}

		return ask.ServerAddedMsg{
			Err: err, Conn: conn, Owner: owner, Albums: found.Albums, Gen: gen, Relinked: false,
		}
	})
}

// Choose finishes a sign-in with the option the user chose among those its approval offered.
//
// It signs in to the source with the key again, or adds the new source. The accounts manager keeps
// the source once it is reached, even when the dialog closes.
//
// Parameters:
//   - gen: the call's number.
//   - flow: the sign-in, past the choice, which the call closes.
//   - name: the name the accounts manager gave a new source as its sign-in started, or "" for one
//     named after its sign-in.
//
// Returns:
//   - tea.Cmd: the add or the sign-in again, which delivers an [ask.ServerAddedMsg].
func (a *Account) Choose(gen uint64, flow signin.Flow, name string) tea.Cmd {
	accts, key, kindName, owner := a.Accounts, a.Key, a.Kind, a.Owner

	return a.Run(func(ctx context.Context) tea.Msg {
		var (
			conn source.Connection
			err  error
		)

		if key != "" {
			conn, err = accts.SignInAgain(ctx, key, flow)
		} else {
			conn, _, err = accts.Add(ctx, kindName, name, flow)
		}

		return ask.ServerAddedMsg{
			Err: err, Conn: conn, Owner: owner, Albums: ask.NoCount, Gen: gen, Relinked: key != "",
		}
	})
}

// Edit gives the source with the key its new name and records the edit, signing in again when in
// gives a secret.
//
// Parameters:
//   - gen: the call's number.
//   - name: the source's new name.
//   - method: the sign-in method.
//   - in: what the edit gives.
//
// Returns:
//   - tea.Cmd: the edit, which delivers an [ask.SourceEditedMsg].
func (a *Account) Edit(gen uint64, name, method string, in *signin.Inputs) tea.Cmd {
	accts, key, owner := a.Accounts, a.Key, a.Owner

	return a.Run(func(ctx context.Context) tea.Msg {
		conn, err := accts.Edit(ctx, key, name, method, in)

		return ask.SourceEditedMsg{Err: err, Owner: owner, Conn: conn, Gen: gen}
	})
}

// Finish finishes a sign-in once the user approved it.
//
// In an edit it saves the edit with the new sign-in. Otherwise it signs in to the source with the
// key again, or adds the new source. Over a target it has the target finish the sign-in.
//
// Parameters:
//   - ctx: bounds the wait for approval and the call after it.
//   - gen: the call's number.
//   - flow: the sign-in, past its first step.
//   - method: the sign-in method the dialog shows, which a target's finish is told.
//   - name: the name the source takes: an edit's new name, or the name the accounts manager gave
//     a new source as its sign-in started, or "" for one named after its sign-in.
//
// Returns:
//   - tea.Cmd: the wait, then the add or the sign-in again, which delivers an
//     [ask.ServerAddedMsg], the edit, which delivers an [ask.SourceEditedMsg], or the target's
//     finish, which delivers the end its target gives.
func (a *Account) Finish(ctx context.Context, gen uint64, flow signin.Flow, method, name string) tea.Cmd {
	accts, key, kindName, edit, owner := a.Accounts, a.Key, a.Kind, a.Edits, a.Owner

	if target := a.Target; target != nil {
		call := kind.Call{Owner: owner, Method: method, Gen: gen}

		return func() tea.Msg { return target.Finish(ctx, call, flow) }
	}

	return func() tea.Msg {
		switch {
		case edit:
			conn, err := accts.EditSignIn(ctx, key, name, flow)

			return ask.SourceEditedMsg{Err: signin.Expired(ctx, err), Owner: owner, Conn: conn, Gen: gen}
		case key != "":
			conn, err := accts.SignInAgain(ctx, key, flow)

			return ask.ServerAddedMsg{
				Err: signin.Expired(ctx, err), Conn: conn, Owner: owner, Albums: ask.NoCount, Gen: gen, Relinked: true,
			}
		default:
			conn, found, err := accts.Add(ctx, kindName, name, flow)

			return ask.ServerAddedMsg{
				Err: signin.Expired(ctx, err), Conn: conn, Owner: owner, Albums: found.Albums, Gen: gen,
				Relinked: false,
			}
		}
	}
}

// Rename gives the source with the key a new name, keeping its credentials and its player.
//
// Parameters:
//   - gen: the call's number.
//   - name: the new name.
//   - label: the kind's label, which a source named after its kind shows as its name.
//
// Returns:
//   - tea.Cmd: the rename, which delivers an [ask.SourceRenamedMsg].
func (a *Account) Rename(gen uint64, name, label string) tea.Cmd {
	accts, key, owner := a.Accounts, a.Key, a.Owner

	return a.Run(func(ctx context.Context) tea.Msg {
		acct, err := accts.Rename(ctx, key, name)
		if err != nil {
			return ask.SourceRenamedMsg{Err: err, Owner: owner, Key: key, Name: "", Gen: gen}
		}

		return ask.SourceRenamedMsg{Err: nil, Owner: owner, Key: key, Name: acct.DisplayName(label), Gen: gen}
	})
}

// SignInAgain signs in to the source with the key again.
//
// Parameters:
//   - gen: the call's number.
//   - method: the sign-in method.
//   - in: the fields.
//
// Returns:
//   - tea.Cmd: the sign-in, which delivers an [ask.ServerAddedMsg].
func (a *Account) SignInAgain(gen uint64, method string, in *signin.Inputs) tea.Cmd {
	accts, key, kindName, owner := a.Accounts, a.Key, a.Kind, a.Owner

	return a.Run(func(ctx context.Context) tea.Msg {
		var conn source.Connection

		flow, _, err := begin(ctx, accts, key, kindName, method, in)
		if err == nil {
			conn, err = accts.SignInAgain(ctx, key, flow)
		}

		return ask.ServerAddedMsg{
			Err: err, Conn: conn, Owner: owner, Albums: ask.NoCount, Gen: gen, Relinked: true,
		}
	})
}

// Start starts a sign-in with method that waits on the user, and takes its first step.
//
// The first step gives the code to approve or the page to open. Start signs in to the source with
// the key again, or to a new source once the accounts manager checked that one may be added, or
// through the target. A first step that is no prompt closes the sign-in.
//
// Parameters:
//   - gen: the call's number.
//   - method: the sign-in method.
//   - in: what the dialog gives the sign-in.
//
// Returns:
//   - tea.Cmd: the start, which delivers a [StartedMsg].
func (a *Account) Start(gen uint64, method string, in *signin.Inputs) tea.Cmd {
	accts, key, kindName, target, owner := a.Accounts, a.Key, a.Kind, a.Target, a.Owner

	return a.Run(func(ctx context.Context) tea.Msg {
		var (
			flow signin.Flow
			name string
			err  error
		)

		if target != nil {
			flow, err = target.Begin(ctx, method, in)
		} else {
			flow, name, err = begin(ctx, accts, key, kindName, method, in)
		}

		if err != nil {
			return StartedMsg{Err: err, Flow: nil, Prompt: signin.Prompt{}, Name: "", Owner: owner, Gen: gen}
		}

		step, err := flow.Next(ctx)

		prompt, ok := step.(signin.Prompt)
		if err != nil || !ok {
			_ = flow.Close()

			return StartedMsg{
				Err: cmp.Or(err, signin.ErrNeedsUser), Flow: nil, Prompt: signin.Prompt{}, Name: "", Owner: owner,
				Gen: gen,
			}
		}

		return StartedMsg{Err: nil, Flow: flow, Prompt: prompt, Name: name, Owner: owner, Gen: gen}
	})
}

// Test tests the login an add or an edit would make, storing nothing.
//
// In an edit, empty secrets test the stored ones.
//
// Parameters:
//   - gen: the call's number.
//   - method: the sign-in method.
//   - in: the fields.
//
// Returns:
//   - tea.Cmd: the test, which delivers a [TestedMsg].
func (a *Account) Test(gen uint64, method string, in *signin.Inputs) tea.Cmd {
	accts, key, kindName, edit, owner := a.Accounts, a.Key, a.Kind, a.Edits, a.Owner

	return a.Run(func(ctx context.Context) tea.Msg {
		var (
			found signin.Result
			err   error
		)

		if edit {
			found, err = accts.TestEdit(ctx, key, method, in)
		} else {
			found, err = accts.Test(ctx, kindName, method, in)
		}

		return TestedMsg{Err: err, Owner: owner, Found: found, Gen: gen}
	})
}

// begin starts a sign-in with method.
//
// It signs in to the source with key again. For a key of "" it signs in to a new source of kind,
// once the accounts manager checked that one may be added.
//
// Parameters:
//   - ctx: bounds the start.
//   - accts: starts the sign-in.
//   - key: the source's key, or "".
//   - kindName: the kind.
//   - method: the sign-in method.
//   - in: what the dialog gives.
//
// Returns:
//   - signin.Flow: the sign-in.
//   - string: the name a new source takes, or "" for one named after its sign-in, or a source
//     signed in to again.
//   - error: the check's or the start's failure.
//
//nolint:ireturn // The accounts manager hands out the flow of a sign-in.
func begin(
	ctx context.Context, accts Accounts, key, kindName, method string, in *signin.Inputs,
) (signin.Flow, string, error) {
	if key != "" {
		flow, err := accts.BeginAgain(ctx, key, method, in)
		if err != nil {
			return nil, "", err //nolint:wrapcheck // The status line says what failed.
		}

		return flow, "", nil
	}

	name, err := accts.CheckNew(ctx, kindName, "")
	if err != nil {
		return nil, "", err //nolint:wrapcheck // The status line says what failed.
	}

	flow, err := accts.Begin(ctx, kindName, method, in)
	if err != nil {
		return nil, "", err //nolint:wrapcheck // The status line says what failed.
	}

	return flow, name, nil
}
