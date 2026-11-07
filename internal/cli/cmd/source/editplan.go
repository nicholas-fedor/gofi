// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// planKind works out what the flags give the source's kind and how the kind plans the edit. The
// kind refuses what it cannot take before anything is asked. A server's address gets the warning
// an add gives for plain http. A new password is asked for on the terminal, once the secrets
// store opens, and the plan takes it.
//
// Parameters:
//   - ctx: bounds the plan, the store and the question.
//   - out: where the warning goes.
//   - accts: the accounts manager.
//   - acct: the source.
//   - decl: the source's kind's declaration.
//   - change: what changes.
//   - opts: asks for the password.
//
// Returns:
//   - *signin.Inputs: what the edit gives.
//   - accounts.EditPlan: the kind's plan.
//   - error: the kind's refusal, the warning's, the store's or the prompt's failure.
func planKind(
	ctx context.Context, out io.Writer, accts *manager.Manager, acct *accounts.Account, decl *accounts.Declaration,
	change *edit, opts *options,
) (*signin.Inputs, accounts.EditPlan, error) {
	in, err := editInputs(acct, decl, change)
	if err != nil {
		return nil, accounts.EditPlan{}, err
	}

	kept := !change.SignIn && !change.QuickConnect

	if !change.Password {
		plan, planErr := planEdit(ctx, accts, acct, in, kept)
		if planErr != nil {
			return nil, accounts.EditPlan{}, planErr
		}

		planErr = warnServer(out, acct, decl, change)
		if planErr != nil {
			return nil, accounts.EditPlan{}, planErr
		}

		return in, plan, nil
	}

	err = warnServer(out, acct, decl, change)
	if err != nil {
		return nil, accounts.EditPlan{}, err
	}

	in.Secrets, err = askPassword(ctx, accts, acct.Kind, in.Text[signin.FieldUser], opts)
	if err != nil {
		return nil, accounts.EditPlan{}, err
	}

	plan, err := planEdit(ctx, accts, acct, in, kept)
	if err != nil {
		return nil, accounts.EditPlan{}, err
	}

	return in, plan, nil
}

// warnServer warns about a server's address at plain http outside a private network, the one the
// edit gives or the server's own.
//
// Parameters:
//   - out: where the warning goes.
//   - acct: the source.
//   - decl: the source's kind's declaration, whose edit takes an address for a server.
//   - change: what changes.
//
// Returns:
//   - error: the write failure.
func warnServer(out io.Writer, acct *accounts.Account, decl *accounts.Declaration, change *edit) error {
	if !slices.Contains(decl.EditFields, signin.FieldURL) {
		return nil
	}

	return warnPlain(out, cmp.Or(change.URL, acct.URL))
}

// planEdit plans an edit through the source's kind, and words a new Jellyfin user's refusal with
// the flags that sign in again.
//
// Parameters:
//   - ctx: bounds the query.
//   - accts: the accounts manager.
//   - acct: the source.
//   - in: what the edit gives.
//   - kept: whether the edit keeps the source's sign-in.
//
// Returns:
//   - accounts.EditPlan: the plan.
//   - error: the kind's refusal, or the query failure.
func planEdit(
	ctx context.Context, accts *manager.Manager, acct *accounts.Account, in *signin.Inputs, kept bool,
) (accounts.EditPlan, error) {
	plan, err := accts.PlanEdit(ctx, acct.Key(), in, kept)
	if errors.Is(err, accounts.ErrNewUserSignsIn) {
		return accounts.EditPlan{}, fmt.Errorf("%w: pass --password or --quick-connect", err)
	}

	return plan, err
}

// editInputs returns what an edit's flags give the source's kind. A server gets its address and,
// for a sign-in that takes one, its user, each the source's own unless a flag changes it. A
// YouTube source gets the ways its flags name.
//
// Parameters:
//   - acct: the source.
//   - decl: the source's kind's declaration.
//   - change: what changes.
//
// Returns:
//   - *signin.Inputs: the inputs.
//   - error: as [browsers.ParseCookies] returns.
func editInputs(acct *accounts.Account, decl *accounts.Declaration, change *edit) (*signin.Inputs, error) {
	switch {
	case slices.Contains(decl.EditFields, youtubelogin.FieldGoogle):
		return youTubeInputs(change)
	case slices.Contains(decl.EditFields, signin.FieldURL):
		in := &signin.Inputs{
			Text:    map[string]string{signin.FieldURL: cmp.Or(change.URL, acct.URL)},
			Secrets: map[string]secrets.Secret{},
		}
		// Quick Connect signs in as whoever approves it, so it takes no user.
		if !change.QuickConnect {
			in.Text[signin.FieldUser] = cmp.Or(change.User, acct.User)
		}

		return in, nil
	default:
		return &signin.Inputs{Text: map[string]string{}, Secrets: map[string]secrets.Secret{}}, nil
	}
}
