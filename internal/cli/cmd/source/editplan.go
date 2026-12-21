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

	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// planKind works out what the flags give the source's kind and how the kind plans the edit.
//
// The kind refuses what it cannot take before anything is asked. A server's address gets the
// warning an add gives for plain http. A new password for the plan is asked for on the terminal,
// once the secrets store opens.
//
// Parameters:
//   - ctx: bounds the plan, the store, and the question.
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
//   - error: the kind's refusal, the warning's, the store's, or the prompt's failure.
func planKind(
	ctx context.Context, out io.Writer, accts *manager.Manager, acct *accounts.Account, decl *accounts.Declaration,
	change *edit, opts *options,
) (*signin.Inputs, accounts.EditPlan, error) {
	in, err := editInputs(acct, decl, change)
	if err != nil {
		return nil, accounts.EditPlan{}, err
	}

	in.SignInAgain = change.SignIn || change.QuickConnect

	if !change.Password {
		plan, planErr := planEdit(ctx, accts, acct, in)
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

	plan, err := planEdit(ctx, accts, acct, in)
	if err != nil {
		return nil, accounts.EditPlan{}, err
	}

	return in, plan, nil
}

// warnServer warns about a server's address at plain http outside a private network, whether it is
// the one the edit gives or the server's own.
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
//
// Returns:
//   - accounts.EditPlan: the plan.
//   - error: the kind's refusal, or the query failure.
func planEdit(
	ctx context.Context, accts *manager.Manager, acct *accounts.Account, in *signin.Inputs,
) (accounts.EditPlan, error) {
	plan, err := accts.PlanEdit(ctx, acct.Key(), in)
	if errors.Is(err, accounts.ErrNewUserSignsIn) {
		return accounts.EditPlan{}, fmt.Errorf("%w: pass --password or --quick-connect", err)
	}

	return plan, err
}

// editInputs returns what an edit's flags give the source's kind. A server gets its address and,
// for a sign-in that takes one, its user, each the source's own unless a flag changes it. A YouTube
// source gets the ways its flags name.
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
			Text:        map[string]string{signin.FieldURL: cmp.Or(change.URL, acct.URL)},
			Secrets:     map[string]secrets.Secret{},
			SignInAgain: false,
		}
		// Quick Connect signs in as whoever approves it, so it takes no user.
		if !change.QuickConnect {
			in.Text[signin.FieldUser] = cmp.Or(change.User, acct.User)
		}

		return in, nil
	default:
		return &signin.Inputs{Text: map[string]string{}, Secrets: map[string]secrets.Secret{}, SignInAgain: false}, nil
	}
}

// youTubeEditClashes reports whether a YouTube edit both sets and clears a way to access the
// account, or has --no-account with another way but --forget-google.
//
// Parameters:
//   - change: what changes.
//
// Returns:
//   - bool: whether its flags clash.
func youTubeEditClashes(change *edit) bool {
	cookies := change.Cookies != ""

	switch {
	case cookies && change.NoCookies, change.Google && (change.NoGoogle || change.ForgetGoogle):
		return true
	case change.NoAccount:
		return cookies || change.NoCookies || change.Google || change.NoGoogle
	default:
		return false
	}
}

// youTubeInputs returns what an edit's flags give a YouTube source.
//
// The cookies are the browser and profile --cookies-from-browser names, or none for --no-cookies
// and --no-account. The Google account is on for --google, forgotten for --forget-google, or off
// for --no-google and --no-account. The inputs leave out a way the flags do not name, and the
// source keeps that way.
//
// Parameters:
//   - change: what changes.
//
// Returns:
//   - *signin.Inputs: the inputs.
//   - error: as [browsers.ParseCookies] returns.
func youTubeInputs(change *edit) (*signin.Inputs, error) {
	cookies, err := editedCookies(change)
	if err != nil {
		return nil, err
	}

	in := &signin.Inputs{Text: map[string]string{}, Secrets: map[string]secrets.Secret{}, SignInAgain: false}
	if cookies != nil || change.NoCookies || change.NoAccount {
		in = youtubelogin.CookiesInputs(cookies)
	}

	switch {
	case change.Google:
		in.Text[youtubelogin.FieldGoogle] = youtubelogin.GoogleOn
	case change.ForgetGoogle:
		in.Text[youtubelogin.FieldGoogle] = youtubelogin.GoogleForget
	case change.NoGoogle || change.NoAccount:
		in.Text[youtubelogin.FieldGoogle] = youtubelogin.GoogleOff
	default:
	}

	return in, nil
}

// editedCookies reads the browser and profile an edit names.
//
// Parameters:
//   - change: what changes.
//
// Returns:
//   - *browsers.Cookies: the browser and profile, or nil when the edit names none.
//   - error: as [browsers.ParseCookies] returns.
func editedCookies(change *edit) (*browsers.Cookies, error) {
	if change.Cookies == "" {
		return nil, nil //nolint:nilnil // An edit that names no browser is no failure.
	}

	cookies, err := browsers.ParseCookies(change.Cookies)
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller names the source.
	}

	return &cookies, nil
}
