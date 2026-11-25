// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/youtube"
)

// Accounts signs in to the sources the dialog asks for and adds them, as the accounts manager
// does. It also signs in to them again and edits them. Its calls run outside the update loop.
// Credentials go only to the secrets store, and a password outlives no call.
//
//nolint:interfacebloat // The dialog reaches each account call of the manager it stands for.
type Accounts interface {
	// Declaration returns what a kind of source declares of itself: its sign-in methods with
	// their pages and edit rules, and the rules its add and edit follow.
	Declaration(kindName string) (accounts.Declaration, error)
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
	// Tools checks yt-dlp and finds the browsers for the YouTube form, or is nil for a dialog that
	// shows no YouTube form.
	Tools *youtube.Tools
	// Target is what the dialog's calls reach for a kind that is no source, or nil for a source,
	// whose calls reach Accounts.
	Target *kind.Target
	// Listed reports whether gofi still lists the source with key, which a dialog that handed
	// over to the secrets store needs to open again. Listed is nil to list every source.
	Listed func(key string) bool
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
	// Now reads the clock a code's countdown counts with. Only a code the service says expires
	// reads it.
	Now func() time.Time
}

// Ended is the end of a call the dialog's [kind.Target] made, which names the dialog that made it.
type Ended interface {
	dialog.Outcome
	// End returns the account the call linked, or "" for a call that links none, and the call's
	// failure, or nil.
	End() (string, error)
}

// formHook is a kind's own form, which the dialog that adds or edits a source of the kind shows in
// place of the fields the kind declares, until the code the form asked for shows alone.
//
// The dialog keeps the status line the form shows and writes, and makes the calls the form asks
// for.
type formHook interface {
	formDrawer
	formHandler
	// Open returns what the form starts as it opens, or nil.
	Open() tea.Cmd
	// Land takes in the outcome of a call the form started itself, and reports whether it was
	// one.
	Land(msg tea.Msg) bool
	// Submit returns the call the form asks for, or nil after it put its refusal in the status
	// line.
	Submit() *youtube.Request
	// Failed moves the focus to the form's action once its call failed.
	Failed()
	// Held returns what the form holds that the dialog opened again gets back, but its secrets.
	Held() any
	// Restore fills the form with what Held returned before.
	Restore(held any)
	// Release wipes the form's secrets as the dialog closes.
	Release()
}

// formDrawer draws a kind's own form.
type formDrawer interface {
	// Draw draws the form in the middle of area, titled title.
	Draw(cv *canvas.Canvas, area *layout.Rect, title string, pal *style.Palette)
	// Gaps returns the form's blank rows in the order a short area leaves them out.
	Gaps() []int
	// DrawOver draws what the form draws over its box as it shows, such as an open menu.
	DrawOver(cv *canvas.Canvas, area, box *layout.Rect, pal *style.Palette)
}

// formHandler takes the keys, clicks and pastes on a kind's own form.
type formHandler interface {
	// Key handles a key press.
	Key(key, text string) youtube.Press
	// Click focuses or presses the control at a place in the focus order, as Key does.
	Click(at int) youtube.Press
	// Paste puts pasted text into the field in focus.
	Paste(text string)
	// Focus returns the control in focus, by its place in the form's focus order.
	Focus() int
}

// YouTube's form is a kind's own form, and the accounts manager serves the dialogs.
var (
	_ formHook = (*youtube.Form)(nil)
	_ Accounts = (*manager.Manager)(nil)
)

// Serves reports whether the dialogs that add and edit a source of kind can open. They need the
// accounts. A kind with a form of its own, as YouTube has, also needs the tools its form checks
// yt-dlp and finds the browsers with.
//
// Parameters:
//   - k: the kind.
//
// Returns:
//   - bool: whether the dialogs open.
func (d *Deps) Serves(k *kind.Kind) bool {
	tooled := d.Tools != nil && d.Tools.Probe != nil && d.Tools.Browsers != nil

	return d.Accounts != nil && (k.NewForm == nil || tooled)
}

// ownLanded hands the kind's own form the outcome of a call it started itself, such as its
// lookups as it opened.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - bool: whether the message was such an outcome.
func (d *Dialog) ownLanded(msg tea.Msg) bool {
	return d.own != nil && d.own.Land(msg)
}

// ownShows reports whether the kind's own form shows: in an add or an edit of a kind that has
// one, until the code it asked for shows alone.
//
// Returns:
//   - bool: whether it shows.
func (d *Dialog) ownShows() bool {
	return d.own != nil && !d.alone()
}

// useForm gives the dialog the kind's own form, when the kind has one, for an add or for the edit
// of src.
//
// Parameters:
//   - src: the source an edit edits, or nil for an add.
func (d *Dialog) useForm(src *ask.Source) {
	if d.kind.NewForm == nil {
		return
	}

	tools := youtube.Tools{Probe: nil, Browsers: nil}
	if d.deps.Tools != nil {
		tools = *d.deps.Tools
	}

	d.own = d.kind.NewForm(&youtube.Host{
		Status: &d.status, Src: src, Word: d.kind.Failures.Word,
		Deps: youtube.Deps{Accounts: d.deps.Accounts, Logins: d.deps.Logins, Run: d.deps.Run, Tools: tools},
	})
}

// ownFailed moves the focus of the kind's own form to its action once a call failed.
func (d *Dialog) ownFailed() {
	if d.own != nil {
		d.own.Failed()
	}
}
