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
	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// edit is what source edit changes. Every field left empty or false keeps what the source has.
type edit struct {
	// Name is the source's new name.
	Name string
	// URL is a server's new address.
	URL string
	// User is a server's new account name.
	User string
	// Cookies is the browser, and the profile, a YouTube source reads cookies from, written as
	// BROWSER[:PROFILE].
	Cookies string
	// Password asks for a server's new password on the terminal.
	Password bool
	// QuickConnect signs in to a Jellyfin server again through Quick Connect.
	QuickConnect bool
	// Google signs a YouTube source in to a Google account.
	Google bool
	// NoGoogle has a YouTube source stop using its Google account, which keeps its client and
	// refresh token in the secrets store.
	NoGoogle bool
	// ForgetGoogle has a YouTube source leave its Google account and delete its client and
	// refresh token.
	ForgetGoogle bool
	// NoCookies has a YouTube source stop reading a browser's cookies.
	NoCookies bool
	// NoAccount has a YouTube source read YouTube as an anonymous viewer.
	NoAccount bool
	// SignIn signs a source in again with the sign-in method it keeps, such as a SoundCloud
	// source's app.
	SignIn bool
}

// editFlag is one flag of source edit beside --name. It says whether the flag is set and names the
// kind's edit fields it changes, at least one of which the kind must declare.
type editFlag struct {
	// name is the flag's name.
	name string
	// changes are the edit fields it changes, by name.
	changes []string
	// set reports whether the flag is set.
	set bool
}

var (
	// errEditWhileRunning is returned by source edit while gofi runs, whose Sources view edits its
	// sources.
	errEditWhileRunning = errors.New("already running: edit sources from its Sources view, or quit it first")
	// errNothingToEdit is returned by source edit when the flags change nothing.
	errNothingToEdit = errors.New("nothing to change: pass --name, or a flag for what the source signs in with")
	// errEditFlag is returned for a flag that does not apply to the source's kind.
	errEditFlag = errors.New("the flag does not apply to the source")
	// signInMethods are the sign-in methods --sign-in signs a source in again with. The edit
	// fields of a kind that takes the flag name one of them.
	signInMethods = []string{signin.MethodApp, signin.MethodGoogle}
	// errYouTubeEditModes is returned when source edit is asked to both set and clear a way to
	// access a YouTube account, or for --no-account with another way.
	errYouTubeEditModes = errors.New("choose --cookies-from-browser or --no-cookies, --google or --no-google " +
		"or --forget-google, and --no-account alone or with --forget-google")
)

// editSource changes a source in place through the accounts manager. The source keeps its ID, and
// with it its songs in the queue and its playlist entries.
//
// A new name passes the checks of an add, and a new address gets the warning an add gives for plain
// http. The source's kind plans the rest of the edit.
//
// A Subsonic server's new password signs in again, and with none its stored token logs in at the
// new address.
//
// A Jellyfin server keeps its token for a new address, and a new password or Quick Connect sign-in
// replaces it.
//
// A YouTube source turns a browser's cookies and a Google account on or off, each on its own, and
// signs in to Google only for an account it keeps no sign-in for, or with --sign-in. Forgetting a
// Google account deletes its client and refresh token.
//
// A SoundCloud source signs in again with --sign-in, with the app it keeps. A Plex server takes a
// new name alone.
//
// The edit is stored only when every check and sign-in passes.
//
// Parameters:
//   - ctx: bounds the checks, the sign-ins, and the writes.
//   - out: where codes, warnings, and the result are reported.
//   - sess: the session, which holds the instance lock.
//   - name: the source's name.
//   - change: what changes.
//   - opts: opens the secrets store, asks for passwords, and signs in.
//
// Returns:
//   - error: [accounts.ErrNoAccount], a refusal when the flags change nothing, a refusal of a flag
//     that does not apply or of a new Jellyfin user without a new sign-in, [accounts.ErrBadName],
//     [accounts.ErrReservedName], or [accounts.ErrExists] before anything is asked, a sign-in
//     failure, or the database or secrets failure.
func editSource(
	ctx context.Context, out io.Writer, sess *session.Session, name string, change *edit, opts *options,
) error {
	acct, err := accounts.Find(ctx, sess.Store, name)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	accts := opts.managerFor(sess)
	decl := accounts.DeclarationOf(acct.Kind, accts)

	changes, err := checkEdit(ctx, sess, &acct, &decl, change)
	if err != nil {
		return err
	}

	newName := cmp.Or(change.Name, acct.Name)

	if !changes {
		_, err = accts.Rename(ctx, acct.Key(), newName)
		if err != nil {
			return err
		}

		return output.Line(out, "Renamed %s to %s.\n", acct.Name, newName)
	}

	summary, err := editKind(ctx, out, accts, &acct, &decl, newName, change, opts)
	if err != nil {
		return fmt.Errorf("edit %s: %w", acct.Name, hintYtdlp(err))
	}

	if newName != acct.Name {
		err = output.Line(out, "Renamed %s to %s.\n", acct.Name, newName)
		if err != nil {
			return err
		}
	}

	return output.Line(out, "Updated %s (%s).\n", newName, summary)
}

// checkEdit refuses these edits before anything is asked:
//   - an edit that changes nothing.
//   - a flag that does not apply to the source's kind.
//   - a way to access a YouTube account both set and cleared, or a browser gofi does not read.
//   - a new name another source has.
//
// Parameters:
//   - ctx: bounds the name's check.
//   - sess: the session.
//   - acct: the source.
//   - decl: the source's kind's declaration.
//   - change: what changes.
//
// Returns:
//   - bool: whether a flag other than --name asks for a change.
//   - error: a refusal when the flags change nothing, a refusal with the name of a flag that
//     does not apply, a refusal of the YouTube ways and browser, the failure of
//     [accounts.CheckRename] for the new name, or the query failure.
func checkEdit(
	ctx context.Context, sess *session.Session, acct *accounts.Account, decl *accounts.Declaration, change *edit,
) (bool, error) {
	changes, err := checkFlags(acct, decl, change)
	if err != nil {
		return false, err
	}

	rename := change.Name != "" && change.Name != acct.Name
	if !changes && !rename {
		return false, errNothingToEdit
	}

	if youTubeEditClashes(change) {
		return false, errYouTubeEditModes
	}

	_, err = editedCookies(change)
	if err != nil {
		return false, err
	}

	if !rename {
		return changes, nil
	}

	//nolint:wrapcheck // accounts errors already say what failed.
	return changes, accounts.CheckRename(ctx, sess.Store, acct, change.Name)
}

// checkFlags refuses a flag that does not apply to the source's kind, since the kind's declaration
// names none of the flag's edit fields.
//
// Parameters:
//   - acct: the source.
//   - decl: the source's kind's declaration.
//   - change: what changes.
//
// Returns:
//   - bool: whether a flag other than --name asks for a change.
//   - error: a refusal with the flag's name.
func checkFlags(acct *accounts.Account, decl *accounts.Declaration, change *edit) (bool, error) {
	browser, google := []string{youtubelogin.FieldBrowser}, []string{youtubelogin.FieldGoogle}
	flags := []editFlag{
		{name: "url", changes: []string{signin.FieldURL}, set: change.URL != ""},
		{name: "user", changes: []string{signin.FieldUser}, set: change.User != ""},
		{name: "password", changes: []string{signin.FieldPassword}, set: change.Password},
		{name: "quick-connect", changes: []string{signin.MethodQuickConnect}, set: change.QuickConnect},
		{name: "cookies-from-browser", changes: browser, set: change.Cookies != ""},
		{name: "google", changes: google, set: change.Google},
		{name: "no-google", changes: google, set: change.NoGoogle},
		{name: "forget-google", changes: google, set: change.ForgetGoogle},
		{name: "no-cookies", changes: browser, set: change.NoCookies},
		{name: "no-account", changes: browser, set: change.NoAccount},
		{name: "sign-in", changes: signInMethods, set: change.SignIn},
	}

	changes := false

	for _, flag := range flags {
		if !flag.set {
			continue
		}

		if !takesAny(decl, flag.changes) {
			return false, fmt.Errorf("%w: --%s for the %s source %s", errEditFlag, flag.name, acct.Kind, acct.Name)
		}

		changes = true
	}

	return changes, nil
}

// takesAny reports whether a kind's edit changes any of fields.
//
// Parameters:
//   - decl: the kind's declaration.
//   - fields: the edit fields, such as "url", or the sign-in methods, such as "app".
//
// Returns:
//   - bool: whether the declaration's edit fields include one of them.
func takesAny(decl *accounts.Declaration, fields []string) bool {
	return slices.ContainsFunc(fields, func(field string) bool { return slices.Contains(decl.EditFields, field) })
}

// editKind makes the change the flags ask of the source beside its name and gives the source its
// new name with it. An edit that signs in again shows the sign-in's steps.
//
// Parameters:
//   - ctx: bounds the sign-ins and the writes.
//   - out: where codes and warnings are reported.
//   - accts: the accounts manager.
//   - acct: the source.
//   - decl: the source's kind's declaration.
//   - name: the source's new name, or its own.
//   - change: what changes.
//   - opts: asks for passwords and signs in.
//
// Returns:
//   - string: what the source signs in with now, for the result.
//   - error: the kind's refusal, the prompt's failure, a sign-in failure, or the database or
//     secrets failure.
func editKind(
	ctx context.Context, out io.Writer, accts *manager.Manager, acct *accounts.Account, decl *accounts.Declaration,
	name string, change *edit, opts *options,
) (string, error) {
	in, plan, err := planKind(ctx, out, accts, acct, decl, change, opts)
	if err != nil {
		return "", err
	}

	if plan.SignIn != "" {
		err = signInAgain(ctx, out, accts, acct, name, plan.SignIn, in, opts)
	} else {
		_, err = accts.Edit(ctx, acct.Key(), name, plan.Method, in)
		if err != nil && in.HasSecret() {
			err = againFailed(additionOf(acct.Kind), err)
		}
	}

	if err != nil {
		return "", err
	}

	edited, err := accts.ByKey(ctx, acct.Key())
	if err != nil {
		return "", err
	}

	return opts.Kinds[acct.Kind].Summary(&edited) //nolint:wrapcheck // The caller names the source.
}
