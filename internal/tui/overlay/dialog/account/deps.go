// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"context"
	"time"

	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
)

// Accounts signs in to the sources the dialog asks for and adds them, as the accounts manager
// does. It also signs in to them again and edits them. Its calls run outside the update loop.
// Credentials go only to the secrets store, and a password outlives no call.
//
//nolint:interfacebloat // The dialog reaches each account call of the manager it stands for.
type Accounts interface {
	// Declaration returns what a kind of source declares of itself: its sign-in methods with
	// their pages and edit rules, and the rules its add and edit follow.
	Declaration(kind string) (accounts.Declaration, error)
	// Test signs in to a source of kind as adding it would, storing nothing.
	Test(ctx context.Context, kind, method string, in *signin.Inputs) (signin.Result, error)
	// CheckNew refuses a kind that is not ready to add, such as YouTube without yt-dlp, and
	// returns the name a new source of kind takes, or "" for one named after its sign-in.
	CheckNew(ctx context.Context, kind, name string) (string, error)
	// Begin starts signing in to a new source of kind, once CheckNew took the add.
	Begin(ctx context.Context, kind, method string, in *signin.Inputs) (signin.Flow, error)
	// BeginAgain starts signing in to the source with key again.
	BeginAgain(ctx context.Context, key, method string, in *signin.Inputs) (signin.Flow, error)
	// Add finishes a sign-in Begin started and adds the source under name, or under a name no
	// source has for "". It registers the source's player.
	Add(ctx context.Context, kind, name string, flow signin.Flow) (source.Connection, signin.Result, error)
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

// Tools checks yt-dlp and finds the browsers yt-dlp reads cookies from, for the YouTube form.
type Tools struct {
	// Probe finds yt-dlp and the JavaScript runtimes it needs, as gofi doctor does.
	Probe func(ctx context.Context) toolchain.Toolchain
	// Browsers lists the browsers yt-dlp reads cookies from, with their profiles on this
	// computer, the ones found first.
	Browsers func(ctx context.Context) ([]browsers.Found, error)
}

// Deps is what the dialog calls outside itself.
type Deps struct {
	// Parent is the context the waits for a code's approval derive from.
	Parent context.Context //nolint:containedctx // The dialog's waits derive from the TUI's lifetime.
	// Accounts signs in to the sources the dialog adds, and to the ones it signs in to again or
	// edits.
	Accounts Accounts
	// Logins reads how a YouTube source reaches its account, as its card says, and whether it
	// keeps a Google sign-in. The YouTube form an edit shows reads them. Logins is nil to read
	// none.
	Logins func(key string) (youtubelogin.Login, bool)
	// Tools checks yt-dlp and finds the browsers for the YouTube form.
	Tools Tools
	// Listed reports whether gofi still lists the source with key, which a dialog that handed
	// over to the secrets store needs to open again. Listed is nil to list every source.
	Listed func(key string) bool
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
	// Now reads the clock a code's countdown counts with. Only a code the service says expires
	// reads it.
	Now func() time.Time
}

// Serves reports whether the dialogs that add and edit a source of kind can open. They need the
// accounts. A kind with a form of its own, as YouTube has, also needs the tools its form checks
// yt-dlp and finds the browsers with.
//
// Parameters:
//   - kind: the kind.
//
// Returns:
//   - bool: whether the dialogs open.
func (d *Deps) Serves(kind *Kind) bool {
	return d.Accounts != nil && (kind.newForm == nil || (d.Tools.Probe != nil && d.Tools.Browsers != nil))
}

// declared returns kind with what it declares of itself, as the accounts hand it out. A kind the
// accounts do not declare, or a dialog with no accounts, keeps the kind as it is.
//
// Parameters:
//   - kind: the kind.
//
// Returns:
//   - Kind: the kind, declared.
func (d *Deps) declared(kind Kind) Kind {
	if d.Accounts == nil {
		return kind
	}

	decl, err := d.Accounts.Declaration(kind.Name)
	if err == nil {
		kind.declare(&decl)
	}

	return kind
}
