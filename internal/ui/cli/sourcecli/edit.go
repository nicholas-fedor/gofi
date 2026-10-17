// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
)

// Edit is what source edit changes. Every field left empty or false keeps what the source has.
type Edit struct {
	// Name is the source's new name.
	Name string
	// URL is a server's new address.
	URL string
	// User is a server's new account name.
	User string
	// Cookies is the browser, and the profile, a YouTube source reads cookies from, written as
	// BROWSER[:PROFILE].
	Cookies string
	// Poll is how often a sign-in checks for approval, or 0 for its default.
	Poll time.Duration
	// Wait is how long a sign-in waits for approval, or 0 for its default.
	Wait time.Duration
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
	// SignIn signs a SoundCloud source in again.
	SignIn bool
}

var (
	// ErrEditWhileRunning is returned by source edit while gofi runs, whose Sources view edits
	// its sources.
	ErrEditWhileRunning = errors.New("already running: edit sources from its Sources view, or quit it first")
	// ErrNothingToEdit is returned by source edit when no flag asks for a change.
	ErrNothingToEdit = errors.New("nothing to change: pass --name, or a flag for what the source signs in with")
	// ErrEditFlag is returned for a flag that does not apply to the source's kind.
	ErrEditFlag = errors.New("the flag does not apply to the source")
	// ErrNewUserSignsIn is returned for a new Jellyfin user without a new sign-in, since the
	// token belongs to the user it signed in as.
	ErrNewUserSignsIn = errors.New("a new user signs in again: pass --password or --quick-connect")
)

// EditSource changes a source in place, keeping its ID, so its songs in the queue and its
// playlist entries stay its own. A new name passes the checks of an add, and a new address gets
// the warning an add gives for plain http. A Subsonic server's new password becomes a new
// salted token, and with none its stored token logs in at the new address. A Jellyfin server
// keeps its token for a new address, and a new password or Quick Connect sign-in replaces it.
// A Plex server takes a new name alone, and signs in again from the Sources view. A YouTube
// source turns a browser's cookies and a Google account on or off, each on its own. Turning a
// Google account off keeps its client and refresh token for when it turns on again, and
// forgetting it deletes them. A SoundCloud source signs in again with --sign-in, with the app it
// keeps. Nothing is stored unless every check and sign-in passes, and the secrets store opens
// only when a change reads or writes credentials.
//
// Parameters:
//   - ctx: bounds the checks, the sign-ins and the writes.
//   - out: where codes, warnings and the result are reported.
//   - sess: the session, which holds the instance lock.
//   - name: the source's name.
//   - edit: what changes.
//   - opts: opens the secrets store, asks for passwords and signs in.
//
// Returns:
//   - error: [accounts.ErrNoAccount], [ErrNothingToEdit], [ErrEditFlag], [ErrNewUserSignsIn],
//     [accounts.ErrBadName], [accounts.ErrReservedName] or [accounts.ErrExists] before anything
//     is asked, a sign-in failure, or the database or secrets failure.
func EditSource(
	ctx context.Context, out io.Writer, sess *session.Session, name string, edit *Edit, opts *Options,
) error {
	acct, err := accounts.Find(ctx, sess.Store, name)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	err = checkEdit(ctx, sess, &acct, edit)
	if err != nil {
		return err
	}

	summary, err := editKind(ctx, out, sess, &acct, edit, opts)
	if err != nil {
		return fmt.Errorf("edit %s: %w", acct.Name, err)
	}

	if edit.Name != "" && edit.Name != acct.Name {
		_, err = accounts.Rename(ctx, sess.Store, &acct, edit.Name)
		if err != nil {
			return err //nolint:wrapcheck // accounts errors already say what failed.
		}

		err = write(out, "Renamed %s to %s.\n", acct.Name, edit.Name)
		if err != nil {
			return err
		}
	}

	if summary == "" {
		return nil
	}

	return write(out, "Updated %s (%s).\n", cmp.Or(edit.Name, acct.Name), summary)
}

// checkEdit refuses an edit before anything is asked: one that changes nothing, a flag that
// does not apply to the source's kind, a new Jellyfin user without a new sign-in, a way to reach
// a YouTube account both set and cleared, and a new name another source has.
//
// Parameters:
//   - ctx: bounds the name's check.
//   - sess: the session.
//   - acct: the source.
//   - edit: what changes.
//
// Returns:
//   - error: [ErrNothingToEdit], [ErrEditFlag] naming the flag, [ErrNewUserSignsIn], as
//     [checkYouTubeEdit] and [accounts.CheckRename] return, or the query failure.
func checkEdit(ctx context.Context, sess *session.Session, acct *accounts.Account, edit *Edit) error {
	changes, err := checkFlags(acct, edit)
	if err != nil {
		return err
	}

	rename := edit.Name != "" && edit.Name != acct.Name
	if !changes && !rename {
		return ErrNothingToEdit
	}

	err = checkKind(acct, edit)
	if err != nil || !rename {
		return err
	}

	return accounts.CheckRename(ctx, sess.Store, acct, edit.Name) //nolint:wrapcheck // accounts errors say what failed.
}

// checkKind refuses what the source's kind cannot take together: a new Jellyfin user without a
// new sign-in, and the YouTube edits [checkYouTubeEdit] refuses.
//
// Parameters:
//   - acct: the source.
//   - edit: what changes.
//
// Returns:
//   - error: [ErrNewUserSignsIn], or as [checkYouTubeEdit] returns.
func checkKind(acct *accounts.Account, edit *Edit) error {
	switch acct.Kind {
	case remote.KindJellyfin:
		if edit.User != "" && !edit.Password && !edit.QuickConnect {
			return ErrNewUserSignsIn
		}

		return nil
	case accounts.KindYouTube:
		return checkYouTubeEdit(edit)
	default:
		return nil
	}
}

// checkFlags refuses a flag that does not apply to the source's kind.
//
// Parameters:
//   - acct: the source.
//   - edit: what changes.
//
// Returns:
//   - bool: whether a flag other than --name asks for a change.
//   - error: [ErrEditFlag] naming the flag.
func checkFlags(acct *accounts.Account, edit *Edit) (bool, error) {
	flags := []struct {
		name string
		set  bool
	}{
		{name: "url", set: edit.URL != ""},
		{name: "user", set: edit.User != ""},
		{name: "password", set: edit.Password},
		{name: "quick-connect", set: edit.QuickConnect},
		{name: "cookies-from-browser", set: edit.Cookies != ""},
		{name: "google", set: edit.Google},
		{name: "no-google", set: edit.NoGoogle},
		{name: "forget-google", set: edit.ForgetGoogle},
		{name: "no-cookies", set: edit.NoCookies},
		{name: "no-account", set: edit.NoAccount},
		{name: "sign-in", set: edit.SignIn},
	}

	var applies []string

	switch acct.Kind {
	case remote.KindSubsonic:
		applies = []string{"url", "user", "password"}
	case remote.KindJellyfin:
		applies = []string{"url", "user", "password", "quick-connect"}
	case accounts.KindYouTube:
		applies = []string{"cookies-from-browser", "google", "no-google", "forget-google", "no-cookies", "no-account"}
	case accounts.KindSoundCloud:
		applies = []string{"sign-in"}
	default:
		// A Plex server, and any other kind, takes a new name alone.
	}

	changes := false

	for _, flag := range flags {
		if !flag.set {
			continue
		}

		if !slices.Contains(applies, flag.name) {
			return false, fmt.Errorf("%w: --%s for the %s source %s", ErrEditFlag, flag.name, acct.Kind, acct.Name)
		}

		changes = true
	}

	return changes, nil
}

// editKind applies the changes of the source's own kind, as the remote and youtube packages
// make them.
//
// Parameters:
//   - ctx: bounds the sign-ins and the writes.
//   - out: where codes and warnings are reported.
//   - sess: the session.
//   - acct: the source.
//   - edit: what changes.
//   - opts: opens the secrets store, asks for passwords and signs in.
//
// Returns:
//   - string: what the source signs in with now, for the result, or "" when the edit changes
//     only the name.
//   - error: the sign-in, database or secrets failure.
func editKind(
	ctx context.Context, out io.Writer, sess *session.Session, acct *accounts.Account, edit *Edit, opts *Options,
) (string, error) {
	switch acct.Kind {
	case remote.KindSubsonic:
		return editSubsonic(ctx, out, sess, acct, edit, opts)
	case remote.KindJellyfin:
		return editJellyfin(ctx, out, sess, acct, edit, opts)
	case accounts.KindYouTube:
		return editYouTube(ctx, out, sess, acct, edit, opts)
	case accounts.KindSoundCloud:
		if !edit.SignIn {
			return "", nil
		}

		return signInSoundCloud(ctx, out, sess, acct, opts)
	default:
		return "", nil
	}
}
