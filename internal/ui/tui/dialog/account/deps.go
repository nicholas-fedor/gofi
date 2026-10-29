// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
)

// Accounts signs in to the sources the dialog asks for, adds them, signs in to them again and
// edits them, as the accounts manager does. Its calls run outside the update loop. Credentials go
// only to the secrets store, and a password outlives no call.
type Accounts interface {
	// Test signs in to a source of kind as adding it would, storing nothing.
	Test(ctx context.Context, kind, method string, in *signin.Inputs) (signin.Result, error)
	// Begin starts signing in to a new source of kind.
	Begin(ctx context.Context, kind, method string, in *signin.Inputs) (signin.Flow, error)
	// BeginAgain starts signing in to the source with key again.
	BeginAgain(ctx context.Context, key, method string, in *signin.Inputs) (signin.Flow, error)
	// Add finishes a sign-in Begin started, adds the source under a name no source has, and
	// registers its player.
	Add(ctx context.Context, kind string, flow signin.Flow) (source.Connection, signin.Result, error)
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
}

// Deps is what the dialog calls outside itself.
type Deps struct {
	// Parent is the context the waits for a code's approval derive from.
	Parent context.Context //nolint:containedctx // The dialog's waits derive from the TUI's lifetime.
	// Accounts signs in to the sources the dialog adds, signs in to again and edits.
	Accounts Accounts
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
	// Now reads the clock a code's countdown counts with. Only a code the service says expires
	// reads it.
	Now func() time.Time
}
