// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"
)

// CheckEdit takes every edit of a Plex server, which changes its name alone.
//
// Returns:
//   - error: nil.
func (Kind) CheckEdit(*accounts.Account, *signin.Inputs) error {
	return nil
}

// Declaration tells the frontends of Plex servers: a server is named by the user and signs in
// through plex.tv, with a code or a link. An edit renames it, and may link it again.
//
// Returns:
//   - accounts.Declaration: the declaration.
func (k Kind) Declaration() accounts.Declaration {
	return accounts.Declaration{
		Name: accounts.KindPlex, Label: tv.Name, Home: "", DefaultName: "", Methods: k.Methods(),
		EditFields: nil, StoreOnSignIn: false, RenewsOnCheck: false, Renames: true, UserSignsIn: false,
		Relink: true,
	}
}

// MethodOf tells no methods of a Plex account apart, since both keep the same tokens.
//
// Returns:
//   - string: "".
func (Kind) MethodOf(*accounts.Account) string {
	return ""
}

// PlanEdit plans an edit of a Plex server. An edit that asks to sign in again links the server
// again through plex.tv with a code. Any other edit renames it alone.
//
// Parameters:
//   - _: the account.
//   - in: what the edit gives, and whether the user asks it to sign in again.
//
// Returns:
//   - accounts.EditPlan: the plan.
//   - error: nil.
func (Kind) PlanEdit(_ *accounts.Account, in *signin.Inputs) (accounts.EditPlan, error) {
	plan := accounts.EditPlan{SignIn: "", Method: "", Forget: nil}
	if in.SignInAgain {
		plan.SignIn = signin.MethodCode
	}

	return plan, nil
}

// Ready reports a Plex server ready to add, since it needs nothing of this computer.
//
// Returns:
//   - error: nil.
func (Kind) Ready(context.Context) error {
	return nil
}

// Summary describes a Plex server by its user and the address gofi reaches it at.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - string: as [accounts.Account.Summary] words it.
//   - error: nil.
func (Kind) Summary(acct *accounts.Account) (string, error) {
	return acct.Summary(), nil
}
