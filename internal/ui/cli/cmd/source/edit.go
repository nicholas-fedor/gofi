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
	"time"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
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
	// errEditFlag is returned for a flag that does not apply to the source's kind.
	errEditFlag = errors.New("the flag does not apply to the source")
	// errNewUserSignsIn is returned for a new Jellyfin user without a new sign-in, since the
	// token belongs to the user it signed in as.
	errNewUserSignsIn = errors.New("a new user signs in again: pass --password or --quick-connect")
)

// editSource changes a source in place, keeping its ID, so its songs in the queue and its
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
//   - change: what changes.
//   - opts: opens the secrets store, asks for passwords and signs in.
//
// Returns:
//   - error: [accounts.ErrNoAccount], [ErrNothingToEdit], errEditFlag, errNewUserSignsIn,
//     [accounts.ErrBadName], [accounts.ErrReservedName] or [accounts.ErrExists] before anything
//     is asked, a sign-in failure, or the database or secrets failure.
func editSource(
	ctx context.Context, out io.Writer, sess *session.Session, name string, change *edit, opts *options,
) error {
	acct, err := accounts.Find(ctx, sess.Store, name)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	err = checkEdit(ctx, sess, &acct, change)
	if err != nil {
		return err
	}

	summary, err := editKind(ctx, out, sess, &acct, change, opts)
	if err != nil {
		return fmt.Errorf("edit %s: %w", acct.Name, err)
	}

	if change.Name != "" && change.Name != acct.Name {
		_, err = accounts.Rename(ctx, sess.Store, &acct, change.Name)
		if err != nil {
			return err //nolint:wrapcheck // accounts errors already say what failed.
		}

		err = output.Line(out, "Renamed %s to %s.\n", acct.Name, change.Name)
		if err != nil {
			return err
		}
	}

	if summary == "" {
		return nil
	}

	return output.Line(out, "Updated %s (%s).\n", cmp.Or(change.Name, acct.Name), summary)
}

// checkEdit refuses an edit before anything is asked: one that changes nothing, a flag that
// does not apply to the source's kind, a new Jellyfin user without a new sign-in, a way to reach
// a YouTube account both set and cleared, and a new name another source has.
//
// Parameters:
//   - ctx: bounds the name's check.
//   - sess: the session.
//   - acct: the source.
//   - change: what changes.
//
// Returns:
//   - error: [ErrNothingToEdit], errEditFlag naming the flag, errNewUserSignsIn, as
//     checkYouTubeEdit and [accounts.CheckRename] return, or the query failure.
func checkEdit(ctx context.Context, sess *session.Session, acct *accounts.Account, change *edit) error {
	changes, err := checkFlags(acct, change)
	if err != nil {
		return err
	}

	rename := change.Name != "" && change.Name != acct.Name
	if !changes && !rename {
		return ErrNothingToEdit
	}

	err = checkKind(acct, change)
	if err != nil || !rename {
		return err
	}

	return accounts.CheckRename(ctx, sess.Store, acct, change.Name) //nolint:wrapcheck // It says what failed.
}

// checkKind refuses what the source's kind cannot take together: a new Jellyfin user without a
// new sign-in, and the YouTube edits checkYouTubeEdit refuses.
//
// Parameters:
//   - acct: the source.
//   - change: what changes.
//
// Returns:
//   - error: errNewUserSignsIn, or as checkYouTubeEdit returns.
func checkKind(acct *accounts.Account, change *edit) error {
	switch acct.Kind {
	case accounts.KindJellyfin:
		if change.User != "" && !change.Password && !change.QuickConnect {
			return errNewUserSignsIn
		}

		return nil
	case accounts.KindYouTube:
		return checkYouTubeEdit(change)
	default:
		return nil
	}
}

// checkFlags refuses a flag that does not apply to the source's kind.
//
// Parameters:
//   - acct: the source.
//   - change: what changes.
//
// Returns:
//   - bool: whether a flag other than --name asks for a change.
//   - error: errEditFlag naming the flag.
func checkFlags(acct *accounts.Account, change *edit) (bool, error) {
	flags := []struct {
		name string
		set  bool
	}{
		{name: "url", set: change.URL != ""},
		{name: "user", set: change.User != ""},
		{name: "password", set: change.Password},
		{name: "quick-connect", set: change.QuickConnect},
		{name: "cookies-from-browser", set: change.Cookies != ""},
		{name: "google", set: change.Google},
		{name: "no-google", set: change.NoGoogle},
		{name: "forget-google", set: change.ForgetGoogle},
		{name: "no-cookies", set: change.NoCookies},
		{name: "no-account", set: change.NoAccount},
		{name: "sign-in", set: change.SignIn},
	}

	var applies []string

	switch acct.Kind {
	case accounts.KindSubsonic:
		applies = []string{"url", "user", "password"}
	case accounts.KindJellyfin:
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
			return false, fmt.Errorf("%w: --%s for the %s source %s", errEditFlag, flag.name, acct.Kind, acct.Name)
		}

		changes = true
	}

	return changes, nil
}

// editKind applies the changes of the source's own kind, as the server and service packages
// make them.
//
// Parameters:
//   - ctx: bounds the sign-ins and the writes.
//   - out: where codes and warnings are reported.
//   - sess: the session.
//   - acct: the source.
//   - change: what changes.
//   - opts: opens the secrets store, asks for passwords and signs in.
//
// Returns:
//   - string: what the source signs in with now, for the result, or "" when the edit changes
//     only the name.
//   - error: the sign-in, database or secrets failure.
func editKind(
	ctx context.Context, out io.Writer, sess *session.Session, acct *accounts.Account, change *edit, opts *options,
) (string, error) {
	switch acct.Kind {
	case accounts.KindSubsonic:
		return editSubsonic(ctx, out, sess, acct, change, opts)
	case accounts.KindJellyfin:
		return editJellyfin(ctx, out, sess, acct, change, opts)
	case accounts.KindYouTube:
		return editYouTube(ctx, out, sess, acct, change, opts)
	case accounts.KindSoundCloud:
		return editSoundCloud(ctx, out, sess, acct, change, opts)
	default:
		return "", nil
	}
}

// serverSummary describes a server as source edit reports it.
//
// Parameters:
//   - acct: the server's account.
//
// Returns:
//   - string: such as nick at https://music.example, or the address alone with no user.
func serverSummary(acct *accounts.Account) string {
	if acct.User == "" {
		return acct.URL
	}

	return acct.User + " at " + acct.URL
}
